// Command grammarforge is the GrammarForge bridge. main loads config, constructs
// dependencies, and starts the listeners — no business logic.
//
// The fast-path correctors (Harper / GECToR) are wired in via a build-tag
// split in fastpath_ort.go (real implementation, needs CGo + ONNX) and
// fastpath_stub.go (no-op stub for CGO_ENABLED=0 builds). This keeps the
// command compilable in CI even without the native libs.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"time"

	"github.com/grammarforge/bridge/internal/config"
	"github.com/grammarforge/bridge/internal/correction"
	"github.com/grammarforge/bridge/internal/dictionary"
	"github.com/grammarforge/bridge/internal/llm"
	"github.com/grammarforge/bridge/internal/ltgrpc"
	ltpb "github.com/grammarforge/bridge/internal/ltgrpc/pb"
	"github.com/grammarforge/bridge/internal/personalization"
	"github.com/grammarforge/bridge/internal/prompt"
	"github.com/grammarforge/bridge/internal/restserver"
	"github.com/grammarforge/bridge/internal/store"
	"github.com/grammarforge/bridge/internal/thesaurus"
	"google.golang.org/grpc"
)

func main() {
	// The JSON logger must be set before the settings load, because the load
	// logs a warning for each setting that it cannot use.
	var level slog.LevelVar
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: &level})))
	cfg := config.FromOS()
	level.Set(parseLevel(cfg.LogLevel))
	if cfg.AutoVocabularyMinFlags < 0 {
		slog.Error("GF_AUTO_VOCABULARY_MIN_FLAGS must not be negative")
		os.Exit(1)
	}
	if cfg.AutoVocabularyMinIgnored < 0 {
		slog.Error("GF_AUTO_VOCABULARY_MIN_IGNORED must not be negative")
		os.Exit(1)
	}
	slog.Info(
		"starting grammarforge bridge",
		"rest_addr", cfg.RESTAddr,
		"grpc_addr", cfg.GRPCAddr,
		"llm_model", cfg.LLMModel,
		"llm_format", cfg.LLMFormat,
		"harper_enabled", cfg.HarperEnabled,
		"gector_model_dir", cfg.GECToRModelDir,
		"personalization_enabled", cfg.PersonalizationEnabled,
		"personalization_ttl", cfg.PersonalizationTTL,
		"semantic_verifier_enabled", cfg.SemanticVerifierEnabled,
		"semantic_verifier_threshold", cfg.SemanticVerifierThreshold,
		"semantic_verifier_model_path", cfg.SemanticVerifierModelPath,
	)

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		if store.IsBusy(err) {
			slog.Error("correction database is busy", "err", err, "help", "Stop the other writer and retry")
		} else {
			slog.Error("correction database unavailable", "err", err, "help", "See README.md#bridge-data-ownership")
		}
		os.Exit(1)
	}
	defer func() { _ = st.Close() }()

	if err := st.PruneOlderThan(cfg.RetentionDays); err != nil {
		slog.Warn("retention prune failed", "err", err)
	}

	// Harper reads the user dictionary when it starts.
	dict, err := dictionary.Open(cfg.HarperUserDictPath)
	if err == nil {
		err = dict.EnsureFile()
	}
	if err != nil {
		slog.Error("user dictionary unavailable", "path", cfg.HarperUserDictPath,
			"err", err, "help", "See README.md#bridge-data-ownership")
		os.Exit(1)
	}

	fast, cleanup := buildFastPath(cfg)
	defer cleanup()

	// Phase-2 P4 prompt-cache personalisation. On by default; the cache
	// reads the accept/reject signal log with a TTL-cached snapshot, so
	// the prompt builder never blocks on a slow store and a personalisation
	// error never fails a correction. When disabled, the prompt builder
	// keeps using the base system prompt byte-identical to the pre-P4
	// behaviour.
	var pb *prompt.Builder
	if cfg.PersonalizationEnabled {
		cache := personalization.NewCache(st, cfg.PersonalizationTTL)
		pb = prompt.NewWithPersonalizer(cfg.LLMFormat, cache)
	} else {
		pb = prompt.New(cfg.LLMFormat)
	}
	// Protected vocabulary: the chat prompts list the user-dictionary words so
	// the LLM stops "correcting" them (the allowlist below only filters output
	// post-hoc). Empty dictionary => byte-identical prompts.
	pb.SetVocabularySource(dict)
	// Seed the configured English dialect into the LLM prompts so the slow path
	// matches Harper's fast-path dialect (e.g. British keeps organise/colour).
	// American (default) appends nothing — the golden-eval baseline is unchanged.
	pb.SetDialect(cfg.HarperDialect)

	// Phase-B TrustedCategories (GF_ESCALATION_TRUSTED_CATEGORIES, default
	// "" = legacy SkipLLMForSpellingOnly semantics). Validate the CSV at
	// startup — any invalid token (unknown, literal "grammar", empty from
	// consecutive commas) makes the WHOLE variable rejected, NOT a silent
	// subset. The legacy [CategorySpelling] setting is exposed as
	// GF_SKIP_LLM_FOR_SPELLING_ONLY (orthogonal to the new set; the two
	// stack when both are present). Enablement is an eval-gated operator
	// action — see the calibration protocol in eval/README.md before
	// setting any value on a deploy.
	trustedCategories, err := config.ParseTrustedCategories(cfg.EscalationTrustedCategories)
	if err != nil {
		slog.Error("GF_ESCALATION_TRUSTED_CATEGORIES rejected; falling back to legacy empty trust set",
			"err", err, "raw", cfg.EscalationTrustedCategories)
		trustedCategories = nil
	}

	defaultLLM := llm.New(llm.Config{
		BaseURL: cfg.LLMBaseURL, Model: cfg.LLMModel, APIKey: cfg.LLMAPIKey, Seed: cfg.LLMSeed,
		// Task 8 (GF_LLM_NBEST_WIRE, default "sequential"): only consulted by
		// CompleteN, which is only ever called once SetNBest has been wired
		// below — copying it unconditionally here mirrors the Seed pattern
		// and keeps llm.Config construction in one place.
		NBestWire: cfg.LLMNBestWire,
	})
	defaultLLM.SetRetryConfig(llmRetryConfigFrom(cfg))
	defaultLLM.SetBreakerConfig(llmBreakerConfigFrom(cfg))

	svc := correction.NewService(
		pb,
		fast,
		defaultLLM,
		st,
		cfg.LLMModel,
		correction.EscalationPolicy{
			MinConfidence:          cfg.EscalateMinConfidence,
			MaxSentenceLen:         cfg.EscalateMaxSentenceLen,
			MinWordsForEscalation:  cfg.EscalateMinWords,
			EscalateOnFastEdit:     cfg.EscalateOnFastEdit,
			SkipLLMForSpellingOnly: cfg.SkipLLMForSpellingOnly,
			TrustedCategories:      trustedCategories,
		},
	)
	if cfg.SentenceCacheSize > 0 {
		svc.SetSentenceCache(cfg.SentenceCacheSize)
	}
	// Task 8 (GF_LLM_NBEST, default 1 = off): N-best LLM sampling with
	// majority-vote merge (correction.MajorityEdits). Only takes effect when
	// cfg.LLMNBest >= 2 AND the configured default LLM client implements
	// correction.NBestLLMClient (llm.Client does, via CompleteN — see
	// internal/llm/client.go); *llm.Client is the only concrete type ever
	// wired to defaultLLM, so the assertion always succeeds in practice, but
	// the check stays defensive rather than assuming it. A failed assertion
	// logs ONE Warn HERE at wiring time (never per request, unlike the
	// GF_ESCALATION_TRUSTED_CATEGORIES rejection above which is also
	// startup-time-only) and leaves SetNBest uncalled, so every request
	// falls through to the legacy single-candidate path untouched.
	if cfg.LLMNBest >= 2 {
		if _, ok := correction.LLMClient(defaultLLM).(correction.NBestLLMClient); ok {
			svc.SetNBest(cfg.LLMNBest, cfg.LLMNBestTemperature)
		} else {
			slog.Warn("GF_LLM_NBEST >= 2 but the configured LLM client does not implement N-best (CompleteN); using the legacy single-candidate path",
				"llm_nbest", cfg.LLMNBest)
		}
	}
	// LLM re-flag suppression: the *dictionary.Store satisfies
	// correction.WordAllowlist (Contains) directly — no adapter needed.
	svc.SetWordAllowlist(dict)
	// LLM over-edit repair: deterministic text-level reverts of measured
	// over-edit classes (see internal/correction/overedit.go), applied to
	// LLM grammar output before diffing. Default on; GF_OVEREDIT_FILTER=false
	// restores legacy behaviour.
	if cfg.OverEditFilterEnabled {
		rules := correction.DefaultNamedOverEditRules()
		// Phase-E dialect spelling guard: append a deterministic
		// US->GB revert (correction.NewDialectSpellingRepair over the
		// embedded VarCon lexicon) so the user's British spelling
		// survives an LLM Americanization. The conditional wraps the
		// construction call itself so American deploys never parse the
		// 316KB embed. v1 only ships the British direction (the
		// embedded lexicon contains only ->British pairs); enabling on
		// a non-british HarperDialect is intentionally a no-op so the
		// operator can flip the flag in advance without affecting
		// current deploys. Default OFF — enabling is an eval-gated
		// operator action after the Phase-E gates pass (full cold
		// golden 125/125 + clean-text FP at or below Phase-A baseline
		// for the british register). See plans/2026-07-04-bridge-quality-quartet.md.
		if cfg.DialectSpellingGuard && cfg.HarperDialect == "british" {
			rules = append(rules, correction.NamedOverEditRule{
				ID:     correction.DialectSpellingRevertRuleID,
				Repair: correction.NewDialectSpellingRepair(correction.BritishLexicon()),
			})
		}
		svc.SetOverEditRules(rules)
	}
	// Deterministic a/an article fix: applied after the over-edit chain and
	// before diffing. Fixes silent-h words Harper's letter-based AnA rule
	// misses ("a honest"→"an honest", "a hour"→"an hour", etc.). Default on;
	// GF_ARTICLE_FIX=false disables. The full cold golden eval is the FP gate
	// before expanding the silent-h stem list (see internal/correction/article.go).
	svc.SetArticleFix(cfg.ArticleFixEnabled)
	// Harper irregular-plural possessive misfire repair: applied to Harper
	// fast-path suggestions before merging. Replaces confident-wrong
	// possessive suggestions (tooths→tooth's, womans→woman's,
	// luggages→luggage's) with the correct plural (teeth, women, luggage).
	// Default on; GF_IRREGULAR_PLURAL_FIX=false disables.
	svc.SetIrregularPluralFix(cfg.IrregularPluralFixEnabled)
	// Harper mid-sentence capitalization misfire filter: applied to fast-path
	// suggestions per-corrector. Drops capitalization-only edits of
	// unambiguous function words (e.g. on→On, he→He) at non-sentence-start
	// positions. Proper nouns (taipei→Taipei), "i"→"I", and true
	// sentence-start capitalizations are always preserved. Default on;
	// GF_CAPITALIZATION_FIX=false disables.
	svc.SetCapitalizationFix(cfg.CapitalizationFixEnabled)
	svc.SetSkipAfrikaansSentences(cfg.SkipAfrikaansSentences)
	svc.SetFastPathChatFilters(cfg.FastPathChatFilters)
	svc.SetFastPathTerseChatFilter(cfg.FastPathTerseChatFilter)
	svc.SetFastPathPairedCapitalization(cfg.FastPathPairedCapitalization, cfg.FastPathPairedCapitalizationMinConfidence)
	svc.SetFastPathSpellingFilter(cfg.FastPathSpellingFilter)
	svc.SetGECToRMinConfidence(cfg.GECToRMinConfidence)
	svc.SetGECToRChatMinConfidence(cfg.GECToRChatMinConfidence)
	svc.SetFastPathSkipUnfinishedWord(cfg.FastPathSkipUnfinishedWord)
	svc.SetFastPathSkipNonProseSpelling(cfg.FastPathSkipNonProseSpelling)
	svc.SetFastPathSkipNameSpelling(cfg.FastPathSkipNameSpelling)
	svc.SetFastPathChatSkipDistantSpelling(cfg.FastPathChatSkipDistantSpelling)
	svc.SetHarperChatDisabledRules(cfg.HarperChatDisabledRules)
	svc.SetFastPathChatSkipCapitals(cfg.FastPathChatSkipCapitals)
	// Merge-not-replace escalation composition (experimental spike; default
	// "" keeps the measured replace semantics). See correction.MergeFastEdits*.
	if cfg.MergeFastEditsMode != "" {
		svc.SetMergeFastEditsMode(cfg.MergeFastEditsMode)
	}
	// Fast-hint prompt-injection spike (GF_FAST_HINTS, default off): when
	// on, Harper's SPELLING candidates are appended to the escalation
	// prompt as arbitration hints. SPIKE — keep/revert is gated on the
	// full cold golden eval. The default is unconditional (SetFastHintsEnabled
	// with false is a no-op), so wiring the env flag here is the single
	// switch.
	svc.SetFastHintsEnabled(cfg.FastHintsEnabled)

	// Task 6 (GF_LLM_SENTENCE_CONTEXT, default off): when on, the per-sentence
	// pipeline sends each sentence's ±1 neighbor sentence alongside it as
	// reference-only context, so the LLM can resolve cross-sentence
	// references/tense/pronouns. Unconditional call (SetSentenceContext with
	// false is a no-op), mirroring SetFastHintsEnabled above — only takes
	// effect together with the sentence pipeline (GF_SENTENCE_CACHE_SIZE > 0).
	svc.SetSentenceContext(cfg.LLMSentenceContext)

	// Phase-C semantic verifier (GF_SEMANTIC_VERIFIER, default off): when
	// on, LLM rewrites whose MiniLM cosine similarity to the original
	// falls below the threshold are discarded before being diffed into
	// suggestions. Best-effort: a load failure logs Warn and returns nil,
	// and the service layer fails OPEN on a nil verifier. The returned
	// cleanup releases the verifier's hugot session on shutdown — always
	// non-nil so the defer is unconditional (mirrors buildFastPath).
	// Enabling is an eval-gated operator action (full cold golden +
	// clean-text FP at or below baseline) — see
	// plans/2026-07-04-bridge-quality-quartet.md.
	if cfg.SemanticVerifierEnabled {
		sv, closeVerifier := buildSemanticVerifier(cfg)
		defer closeVerifier()
		if sv != nil {
			svc.SetSemanticVerifier(sv, cfg.SemanticVerifierThreshold)
		}
	}

	// Phase-D reject suppression (GF_REJECT_SUPPRESSION, default off):
	// when on, the suppressor's stale-while-revalidate cache serves the
	// request path without blocking, and a background goroutine refreshes
	// the rejected pair set on TTL expiry. Best-effort: a failed refresh
	// keeps the last-good set (or empty on cold start) and logs Warn;
	// suppression is therefore opportunistic rather than strict — a
	// suggestion is dropped only when the cache actually contains the
	// matching pair at finalize time. The store is the same one already
	// opened above; TTL is GF_REJECT_SUPPRESSION_TTL_SECONDS (default
	// 300s). Enabling is an eval-gated operator action after the
	// Phase-D gates pass.
	if cfg.RejectSuppressionEnabled {
		svc.SetRejectSuppressor(correction.NewRejectSuppressor(st, cfg.RejectSuppressionTTL))
	}
	if cfg.AutoVocabularyMinFlags > 0 || cfg.AutoVocabularyMinIgnored > 0 {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		svc.StartAutoVocabulary(ctx, st, correction.AutoVocabularyRules{
			MinFlags:   cfg.AutoVocabularyMinFlags,
			TypoGuard:  cfg.AutoVocabularyTypoGuard,
			MinIgnored: cfg.AutoVocabularyMinIgnored,
		}, cfg.RejectSuppressionTTL)
	}

	// Task 3/5 confidence calibration (GF_CONFIDENCE_CALIBRATION /
	// GF_ESCALATION_CALIBRATED, both default off): ONE shared calibrator,
	// TWO independent consumers. GF_CONFIDENCE_CALIBRATION wires
	// SetConfidenceCalibrator, which swaps the raw per-model confidence on
	// /correct responses for the observed (model, category) acceptance
	// rate — DISPLAY-ONLY, routing untouched, and the edits-table audit log
	// always keeps the raw value (see
	// correction.Service.SetConfidenceCalibrator). GF_ESCALATION_CALIBRATED
	// wires SetEscalationCalibrator, which lets ShouldEscalate's calibrated
	// closure skip the LLM for a non-trusted, non-grammar fast set that is
	// calibrated-confident — ROUTING-ONLY, response confidence untouched.
	// Either flag alone is enough to construct the calibrator; each setter
	// is called independently so display-only, routing-only, and both-on
	// are all valid operator states.
	if cfg.ConfidenceCalibration || cfg.EscalationCalibrated {
		cal := correction.NewConfidenceCalibrator(
			st,
			time.Duration(cfg.CalibrationTTLSeconds)*time.Second,
			cfg.CalibrationMinSamples,
			slog.Default(),
		)
		if cfg.ConfidenceCalibration {
			svc.SetConfidenceCalibrator(cal) // display: response confidence values
		}
		if cfg.EscalationCalibrated {
			svc.SetEscalationCalibrator(cal) // routing: the ShouldEscalate closure
		}
	}

	// Inject the rephrase provider factory (this is where internal/llm is
	// allowed — the correction core stays transport-free). The api_key is
	// never logged (mirrors llm.Config.APIKey).
	svc.SetRephraseFactory(func(b correction.RephraseBackend) (correction.LLMClient, error) {
		lcfg := llm.Config{BaseURL: b.BaseURL, Model: b.Model, APIKey: b.APIKey, Seed: cfg.LLMSeed}
		// Every backend the factory builds (rephrase override, tone
		// override, dedicated GF_REPHRASE_*/GF_TONE_* backends) gets the
		// SAME retry/breaker policy as the default LLM client — a flaky or
		// dead override backend must degrade exactly like the default one
		// (bounded retry, then fail fast once its own breaker opens)
		// rather than silently having no resilience at all.
		switch b.Provider {
		case "", "openai":
			c := llm.New(lcfg)
			c.SetRetryConfig(llmRetryConfigFrom(cfg))
			c.SetBreakerConfig(llmBreakerConfigFrom(cfg))
			return c, nil
		case "anthropic":
			c := llm.NewAnthropic(lcfg)
			c.SetRetryConfig(llmRetryConfigFrom(cfg))
			c.SetBreakerConfig(llmBreakerConfigFrom(cfg))
			return c, nil
		default:
			return nil, fmt.Errorf("unknown rephrase provider %q", b.Provider)
		}
	})
	// A configured dedicated rephrase backend (GF_REPHRASE_*) is used when a
	// request carries no per-request override.
	if cfg.RephraseProvider != "" {
		svc.SetRephraseDefaultBackend(&correction.RephraseBackend{
			Provider: cfg.RephraseProvider,
			BaseURL:  cfg.RephraseBaseURL,
			Model:    cfg.RephraseModel,
			APIKey:   cfg.RephraseAPIKey,
		})
	}

	// Tone analysis reuses the rephrase factory; wire its cache, gate, and
	// optional dedicated backend (GF_TONE_* -> falls back to rephrase -> llm).
	svc.SetToneCache(cfg.ToneCacheSize)
	svc.SetToneConfig(cfg.ToneEnabled, cfg.ToneMinChars)
	svc.SetCompleteEnabled(cfg.CompleteEnabled)
	svc.SetCompleteCache(cfg.CompleteCacheSize)
	svc.SetCompleteTemperature(cfg.CompleteTemperature)
	if cfg.ToneProvider != "" {
		svc.SetToneDefaultBackend(&correction.RephraseBackend{
			Provider: cfg.ToneProvider,
			BaseURL:  cfg.ToneBaseURL,
			Model:    cfg.ToneModel,
			APIKey:   cfg.ToneAPIKey,
		})
	}

	// Offline /synonyms (Moby Thesaurus II, public domain). Loaded once
	// at startup; a missing file is a no-op, not a crash — the route
	// stays on the wire and returns empty arrays until the operator
	// runs bridge/scripts/fetch-thesaurus.sh. Mirrors the user
	// dictionary's "best-effort, log on failure" wiring.
	th, thErr := thesaurus.Load(cfg.ThesaurusPath)
	if thErr != nil {
		slog.Warn("thesaurus load failed; /synonyms returns empty", "path", cfg.ThesaurusPath, "err", thErr)
		th = nil
	} else {
		slog.Info("thesaurus loaded", "path", cfg.ThesaurusPath, "headwords", th.Size())
	}
	svc.SetThesaurus(th)
	svc.SetSynonymsConfig(cfg.SynonymsEnabled)

	go func() {
		lis, err := net.Listen("tcp", cfg.GRPCAddr)
		if err != nil {
			slog.Error("grpc listen", "err", err)
			os.Exit(1)
		}
		gs := grpc.NewServer()
		ltpb.RegisterMLServerServer(gs, ltgrpc.NewServer(svc))
		slog.Info("grpc server listening", "addr", cfg.GRPCAddr)
		if err := gs.Serve(lis); err != nil {
			slog.Error("grpc serve", "err", err)
		}
	}()

	rest := restserver.New(restserver.Config{Addr: cfg.RESTAddr}, svc)
	rest.SetDictionary(dict)
	if err := rest.Start(); err != nil {
		slog.Error("rest server failed", "err", err)
		os.Exit(1)
	}
}

func parseLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// llmRetryConfigFrom translates config.Config's GF_LLM_RETRY_* fields into
// an llm.RetryConfig. Every llm.Client/llm.AnthropicClient the bridge
// constructs is given the SAME retry policy (see the two call sites above).
func llmRetryConfigFrom(cfg config.Config) llm.RetryConfig {
	return llm.RetryConfig{
		Enabled:    cfg.LLMRetryEnabled,
		MaxRetries: cfg.LLMRetryMaxRetries,
		BaseDelay:  cfg.LLMRetryBaseDelay,
		MaxDelay:   cfg.LLMRetryMaxDelay,
	}
}

// llmBreakerConfigFrom translates config.Config's GF_LLM_BREAKER_* fields
// into an llm.BreakerConfig. Every llm.Client/llm.AnthropicClient the
// bridge constructs gets its OWN breaker instance (SetBreakerConfig
// replaces the instance) built from this same policy — a dead override
// backend's breaker never affects the default backend's, and vice versa.
func llmBreakerConfigFrom(cfg config.Config) llm.BreakerConfig {
	return llm.BreakerConfig{
		Enabled:          cfg.LLMBreakerEnabled,
		FailureThreshold: cfg.LLMBreakerThreshold,
		Cooldown:         cfg.LLMBreakerCooldown,
	}
}
