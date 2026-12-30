package correction

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/grammarforge/bridge/internal/thesaurus"
	"golang.org/x/sync/singleflight"
)

// Service orchestrates the correction pipeline:
//  1. Run all fast correctors in order (Harper → GECToR). Best-effort: any
//     corrector that errors is logged and skipped.
//  2. Merge/dedup the fast suggestions (greedy by confidence DESC).
//  3. If the policy says escalate, feed the ORIGINAL text to the LLM and
//     replace the result with the diff of the LLM's final output against the
//     ORIGINAL. LLM errors fall back to the fast-path result (logged).
//  4. Log the combined correction (best-effort; log failures are swallowed).
//  5. Tag every returned suggestion with the logged id.
//
// The Service never mutates the text. Clients apply suggestions.
type Service struct {
	pb                     PromptBuilder
	fast                   []Corrector
	llm                    LLMClient
	store                  Store
	baseModel              string
	policy                 EscalationPolicy
	log                    *slog.Logger
	rephraseFactory        RephraseClientFactory
	rephraseDefaultBackend *RephraseBackend
	// allowlist is the user-dictionary allowlist consulted at finalize time
	// to drop LLM re-flags of words the user has added (the LLM was not
	// given the dictionary, so a confident-wrong fast edit could otherwise
	// be re-emitted on escalation). Optional; nil = no filtering.
	allowlist WordAllowlist
	// overEditRules is the LLM over-edit repair chain (see overedit.go).
	// Applied to the LLM's grammar output BEFORE diffToSuggestions on both
	// LLM paths — text-level repair is load-bearing because the diff can
	// fuse wanted and unwanted edits into one suggestion. nil = no repair
	// (byte-identical legacy behaviour). NOT applied to the style pass or
	// rephrase (intentional rewrites).
	overEditRules []NamedOverEditRule
	// overEditFirings counts, per rule, how many times repairOverEdits
	// observed that rule actually change the text (a "firing"). Indexed
	// positionally with overEditRules — allocated once in SetOverEditRules
	// so the hot path (repairOverEdits) never allocates or touches a map;
	// see cache_metrics.go for how the counts are read out keyed by rule ID.
	overEditFirings []uint64
	// mergeFastEditsMode selects the escalation result composition
	// (GF_MERGE_FAST_EDITS spike). "" (default) = legacy REPLACE semantics:
	// the LLM diff is the whole result and fast-path edits are advisory
	// only. MergeFastEditsGECToR / MergeFastEditsAll = merge-not-replace:
	// fast edits that do not conflict with any LLM edit are appended (the
	// LLM stays authoritative on conflicts), trading precision for recall.
	//
	// MEASURED AND REJECTED (2026-06-10 full cold golden eval): gector mode
	// dropped 125/125 -> 120/125, all mode -> 118/125 (incl. clean-text FPs
	// on code). Two unfixable-by-span-geometry classes: (1) the fast path
	// inserts the same logical token at a DIFFERENT offset than the LLM's
	// equivalent insertion ("listen to to me", "had had already"), and
	// (2) confident-wrong fast edits on spans the LLM correctly left alone
	// ("mice ran"->"running"). Keep "" unless a semantic-equivalence-aware
	// merge is built; re-enabling gates on the full cold eval. See
	// .opencode/specs/2026-06-10-merge-not-replace-spike.md.
	mergeFastEditsMode string
	// fastHintsEnabled toggles GF_FAST_HINTS: when true, the escalation
	// prompt is rendered with Harper's SPELLING candidates as arbitration
	// hints. Default false (zero value). Hints are deterministic per
	// sentence so the sentence-cache key (which hashes only
	// Build(req).System) stays consistent across flag toggles.
	//
	// MEASURED AND REJECTED (2026-06-10 full cold golden eval): hints on
	// dropped 125/125 -> 123/125 — the gibberish-token miss IS fixed, but
	// the appended prompt block perturbed unrelated edits (contraction
	// expansion, a masked lie/lay fix). Keep false; re-enabling gates on
	// the full cold eval. See config.FastHintsEnabled and
	// .opencode/specs/2026-06-10-fast-hint-spike.md.
	fastHintsEnabled bool
	// sentenceCache memoizes per-sentence suggestion sets. nil => legacy
	// whole-text path; populated by SetSentenceCache to enable the sentence
	// pipeline (segment + per-sentence cache lookup + span reassembly).
	sentenceCache *sentenceCache
	// sentenceContext gates Task 6 (GF_LLM_SENTENCE_CONTEXT): when true, the
	// per-sentence loop in Correct populates each segment's Request.Context
	// with its ±1 sentence neighbor text (see neighborContext), which the
	// chat-path prompt builder renders as a reference-only envelope (see
	// prompt.Builder.Build). Default false (zero value) — a disabled flag
	// leaves every Request.Context "" and the wire payload byte-identical to
	// pre-Task-6 behaviour. The whole-text fallback path (len(segs) < 2)
	// never populates Context regardless of this flag — there are no
	// neighbor segments to draw from.
	sentenceContext bool
	// tone analysis (mirrors the rephrase backend resolution; reuses
	// rephraseFactory). toneDefaultBackend is the GF_TONE_* backend (nil =>
	// fall back to the rephrase default, then s.llm). toneCache memoizes tags
	// per text-unit. toneEnabled gates the feature; toneMinChars floors the
	// field path.
	toneDefaultBackend *RephraseBackend
	toneCache          *toneCache
	toneEnabled        bool
	toneMinChars       int
	// completeEnabled gates the /complete endpoint (default false). Mirrors
	// toneEnabled: off until the operator enables it in the deploy compose.
	completeEnabled bool
	// completeCache memoizes continuations per source+text (no fast path on
	// the completion endpoint, so the cache is the only LLM-call elision).
	completeCache *completeCache
	// completeTemperature is the default sampling temperature for completion
	// (a per-request value overrides it). 0 keeps completion greedy.
	completeTemperature float64
	// Synonyms (Moby Thesaurus II, public domain). The thesaurus is loaded
	// once at startup into a frozen lookup map; nil = uninitialised, and
	// the lookup short-circuits to nil without panicking. synonymsEnabled
	// is the GF_SYNONYMS_ENABLED gate; when false the /synonyms endpoint
	// returns an empty array (the route is always on the wire — the gate
	// only controls the payload, not the status code).
	thesaurus       *thesaurus.Thesaurus
	synonymsEnabled bool
	// articleFix enables the deterministic a/an article repair applied to
	// LLM output before diffing (see article.go). Default false (zero value);
	// enabled by SetArticleFix(true) / GF_ARTICLE_FIX=true. Mirrors the
	// overEditRules pattern: text-level repair before diffToSuggestions so
	// the fix fires even when the LLM misses it.
	articleFix bool
	// semVerifier is the optional meaning-similarity gate applied to the
	// LLM grammar output before diffing (see SemanticVerifier). nil = gate
	// disabled; the helper returns true on a nil receiver. When configured
	// with semThreshold > 0, a similarity score below threshold rejects the
	// LLM rewrite: on escalation, the fast-path suggestion set survives;
	// on the LLM-only path, the grammar result is empty (the picky style
	// pass still runs).
	semVerifier SemanticVerifier
	// semThreshold is the similarity cutoff below which the LLM rewrite is
	// discarded. 0 / negative = gate disabled; the helper short-circuits
	// without consulting the verifier.
	semThreshold float64
	// rejectSuppressor drops suggestions matching the user's rejected
	// personalization pairs (see RejectSuppressor). It hardens the
	// prompt-level "Do NOT change X" lines against LLM non-compliance by
	// deterministically removing the rejected pair from the suggestion
	// set. nil = no filtering (zero value; byte-identical legacy
	// behaviour). Default OFF; wired in main only when GF_REJECT_SUPPRESSION
	// is on after the Phase-D gates pass. The Suppressor's
	// stale-while-revalidate cache means an expired or not-yet-built
	// snapshot never blocks the request.
	rejectSuppressor *RejectSuppressor
	autoVocabulary   *autoVocabulary
	// irregularPluralFix enables the Harper irregular-plural possessive
	// misfire repair (see irregular_plural.go). When true,
	// repairIrregularPluralPossessive is applied to the Harper fast-path
	// suggestions before they are merged, replacing confident-wrong
	// possessive suggestions (tooths→tooth's) with the correct plural
	// (teeth). Default false (zero value); enabled by
	// SetIrregularPluralFix(true) / GF_IRREGULAR_PLURAL_FIX=true (default
	// true in config).
	irregularPluralFix bool
	// capitalizationFix enables the Harper mid-sentence capitalization
	// misfire filter (see capitalization.go). When true,
	// dropMidSentenceCapitalization is applied to the fast-path suggestions
	// per-corrector, dropping capitalization-only edits of unambiguous
	// function words at non-sentence-start positions (e.g. on→On, he→He
	// after a comma). Proper nouns (taipei→Taipei), "i"→"I", and true
	// sentence-start capitalizations are always preserved. Default false
	// (zero value); enabled by SetCapitalizationFix(true) /
	// GF_CAPITALIZATION_FIX=true (default true in config).
	capitalizationFix      bool
	chatFilters            bool
	terseChatFilter        bool
	pairedCapitalization   *pairedCapitalizationConfig
	fastPathSpellingFilter bool
	gectorMinConfidence    float64
	gectorChatLimits       GECToRChatLimits
	longerWords            LongerWordFinder
	skipNonProseSpelling   bool
	skipAfrikaans          bool
	skipNameSpelling       bool
	skipDistantSpelling    bool
	chatDisabledRules      []string
	skipChatCapitals       bool
	// sf collapses concurrent identical-key correctOnce calls onto ONE
	// execution (singleflight escalation quick-win). Debounce races (a
	// client re-sending the same keystroke-triggered check before the first
	// reply lands) and multiple simultaneous clients checking the same
	// unmodified text are the common case; without this, each concurrent
	// miss pays its own full fast-path-plus-LLM cost even though they would
	// produce byte-identical output. Keyed the same way as the sentence
	// cache (sentenceCacheKey — model + system prompt + text + picky), on
	// BOTH the sentence-loop path and the whole-text fallback path (see
	// Correct). The zero value is a ready-to-use singleflight.Group; no
	// constructor wiring needed. Every caller that piggybacks on an
	// in-flight Do() gets the SAME underlying []Suggestion value back (that
	// is the whole point of singleflight), so callers MUST defensively copy
	// before applying any caller-specific mutation (e.g. the sentence
	// path's span-offset shift) — see the copies taken right after every
	// sf.Do call below. Logging (finalize) still runs once per caller, so
	// /signal and the stored Event stay per-request as today; only the
	// expensive compute is shared.
	sf singleflight.Group
	// sfDedupCount counts every sf.Do call that returned shared=true — i.e.
	// every time a caller piggybacked on an in-flight correctOnce instead of
	// paying for its own, on EITHER the whole-text or sentence-loop path.
	// Surfaced via CacheMetrics for the /stats cache_metrics block. Atomic:
	// bumped from whichever goroutine's Correct call observed shared=true.
	sfDedupCount uint64
	// confidenceCalibrator, when set, replaces each returned suggestion's
	// display Confidence with the observed (model, category) acceptance rate
	// (see calibration.go). nil (zero value) = no calibration; confidences
	// stay raw. Applied in finalize AFTER store.LogCorrection — see that
	// call site for why the ordering is load-bearing.
	confidenceCalibrator *ConfidenceCalibrator
	// escalationCalibrator, when set, is consulted by ShouldEscalate's
	// calibrated closure (see correctOnce) to let a high-calibrated-
	// confidence non-trusted, non-grammar fast set skip the LLM (Task 5,
	// GF_ESCALATION_CALIBRATED). ROUTING, not display: it never touches a
	// returned suggestion's Confidence field — that is confidenceCalibrator's
	// job. Deliberately a separate field/setter from confidenceCalibrator so
	// display-only, routing-only, and both-on are all independently
	// selectable operator states.
	escalationCalibrator *ConfidenceCalibrator
	// nbestN is the Task 8 N-best candidate count (GF_LLM_NBEST). >= 2
	// enables the feature at both LLM call sites (see SetNBest,
	// tryNBestEscalation, tryNBestLLMOnly); the zero value (SetNBest never
	// called) behaves identically to 1 — both fail the `< 2` gate, so the
	// legacy single-candidate Complete path runs byte-identical to before
	// this feature existed.
	nbestN int
	// nbestTemperature is the sampling temperature applied ONLY to N-best
	// candidate prompts (see SetNBest). The legacy single-candidate path's
	// Prompt.Temperature (0 for correction: greedy, golden-eval stable) is
	// never touched by this — each tryNBest* helper builds its OWN Prompt
	// copy for the N-best call, leaving the prompt builder's original value
	// intact for any fallback Complete call.
	nbestTemperature float64
}

// MergeFastEditsMode values for Service.mergeFastEditsMode
// (config GF_MERGE_FAST_EDITS).
const (
	MergeFastEditsOff    = ""       // legacy replace semantics (default)
	MergeFastEditsGECToR = "gector" // merge non-conflicting GECToR edits only
	MergeFastEditsAll    = "all"    // merge all non-conflicting fast edits
	// *-word variants: conflict is decided on whitespace-delimited WORD
	// zones instead of raw spans, with a zero-width insertion claiming
	// BOTH flanking words. Fixes the span spike's kill class 1 (the same
	// logical insertion at a different offset — "listen to to me") but by
	// construction NOT class 2 (confident-wrong fast edits on words the
	// LLM deliberately left alone). Spike 2026-06-10; gated on the full
	// benchmark ladder.
	MergeFastEditsGECToRWord = "gector-word" // word zones, GECToR edits only
	MergeFastEditsAllWord    = "all-word"    // word zones, all fast edits
)

// NewService wires the pipeline. baseModel is recorded on each logged event.
// policy gates when the LLM is consulted; see EscalationPolicy.
func NewService(pb PromptBuilder, fast []Corrector, llm LLMClient, store Store, baseModel string, policy EscalationPolicy) *Service {
	return &Service{
		pb:        pb,
		fast:      fast,
		llm:       llm,
		store:     store,
		baseModel: baseModel,
		policy:    policy,
		log:       slog.Default(),
	}
}

// SetRephraseFactory injects the one-shot provider builder used for rephrase
// overrides (and the configured default rephrase backend). Optional; when
// unset, all rephrase calls use the default llm.
func (s *Service) SetRephraseFactory(f RephraseClientFactory) { s.rephraseFactory = f }

// SetRephraseDefaultBackend sets a dedicated default rephrase backend, used when
// a request carries NO override. nil => fall back to the service's default llm.
func (s *Service) SetRephraseDefaultBackend(b *RephraseBackend) { s.rephraseDefaultBackend = b }

// SetSentenceCache enables the per-sentence pipeline with an LRU of `size`
// sentence entries. Disabled (whole-text behaviour, unchanged) when never
// called or size <= 0.
func (s *Service) SetSentenceCache(size int) { s.sentenceCache = newSentenceCache(size) }

// SetSentenceContext enables or disables Task 6 (GF_LLM_SENTENCE_CONTEXT):
// when true, the per-sentence loop in Correct populates each segment's
// Request.Context with its ±1 sentence neighbor text before it reaches the
// prompt builder / LLM / sentence cache. Default false (zero value, never
// calling this setter); byte-identical to pre-Task-6 behaviour. Only
// affects the multi-segment sentence-loop path — the whole-text fallback
// (len(segs) < 2) has no neighbor segments and never populates Context.
func (s *Service) SetSentenceContext(enabled bool) { s.sentenceContext = enabled }

// SetWordAllowlist injects the user-dictionary allowlist consulted at
// finalize time to drop LLM re-flags of words the user has added. Optional;
// nil (zero value) = no filtering.
func (s *Service) SetWordAllowlist(a WordAllowlist) { s.allowlist = a }

// SetOverEditRules injects the LLM over-edit repair chain applied to LLM
// grammar output before diffing (see overedit.go). Optional; nil = no repair.
// Allocates the firing-counter slice sized to len(rules) so repairOverEdits
// never allocates on the hot path.
func (s *Service) SetOverEditRules(rules []NamedOverEditRule) {
	s.overEditRules = rules
	s.overEditFirings = make([]uint64, len(rules))
}

// SetArticleFix enables or disables the deterministic a/an article repair
// (GF_ARTICLE_FIX). When enabled, applyArticleFixes is applied to the LLM
// output after repairOverEdits and before diffToSuggestions on the escalation
// path, so silent-h corrections ("a honest"→"an honest") fire even when the
// LLM misses them. Default false (zero value); set true in main when
// GF_ARTICLE_FIX is enabled (default true).
func (s *Service) SetArticleFix(enabled bool) { s.articleFix = enabled }

// SetIrregularPluralFix enables or disables the Harper irregular-plural
// possessive misfire repair (GF_IRREGULAR_PLURAL_FIX). When enabled,
// repairIrregularPluralPossessive is applied to the raw Harper suggestions
// before they are merged into the fast-path result, replacing confident-wrong
// possessive suggestions (tooths→tooth's, womans→woman's, luggages→luggage's)
// with the correct plural (teeth, women, luggage). Default false (zero value);
// set true in main when GF_IRREGULAR_PLURAL_FIX is enabled (default true).
func (s *Service) SetIrregularPluralFix(enabled bool) { s.irregularPluralFix = enabled }

// SetCapitalizationFix enables or disables the Harper mid-sentence
// capitalization misfire filter (GF_CAPITALIZATION_FIX). When enabled,
// dropMidSentenceCapitalization is applied to the raw fast-path suggestions
// per-corrector, dropping capitalization-only edits of unambiguous function
// words (e.g. on→On, he→He) at non-sentence-start positions. Proper nouns,
// "i"→"I", and true sentence-start capitalizations are always preserved.
// Default false (zero value); set true in main when GF_CAPITALIZATION_FIX is
// enabled (default true).
func (s *Service) SetCapitalizationFix(enabled bool) { s.capitalizationFix = enabled }

// SetSemanticVerifier installs the meaning-similarity gate. v nil or
// threshold <= 0 disables the gate (the helper short-circuits without
// calling Similarity). On rejection the gate preserves the fast-path
// suggestion set on the escalation branch and yields an empty grammar
// result on the LLM-only branch; the picky style pass still runs in both
// cases. The verifier is invoked once per LLM response, after repairOverEdits
// and (if enabled) the article fix.
func (s *Service) SetSemanticVerifier(v SemanticVerifier, threshold float64) {
	s.semVerifier = v
	s.semThreshold = threshold
}

// SetRejectSuppressor installs the personalization-driven drop filter
// applied at finalize time. nil disables the filter (byte-identical
// legacy behaviour). Default unset; wired in main only when
// GF_REJECT_SUPPRESSION is on. The Suppressor's stale-while-revalidate
// cache means the drop is best-effort: an expired or not-yet-built
// snapshot serves the current (possibly empty) set without blocking,
// so suppression is opportunistic rather than strict.
func (s *Service) SetRejectSuppressor(r *RejectSuppressor) { s.rejectSuppressor = r }

// SetConfidenceCalibrator installs the display-confidence calibrator (see
// ConfidenceCalibrator). nil (never calling this setter) disables
// calibration; every returned suggestion keeps its raw model confidence.
//
// Ordering is load-bearing: finalize calls store.LogCorrection with the RAW
// suggestion confidences FIRST, and only AFTER logging does it overwrite the
// in-memory Suggestion.Confidence values for the response. The edits table's
// `confidence` column is the audit trail of what the model actually
// believed at correction time; if the calibrator's output were logged
// instead, later SignalRates queries (which the calibrator itself reads)
// would be computed over calibrated numbers, letting the calibrator's
// output feed back into its own future input. Logging raw and mutating only
// the response copy keeps the log an independent ground truth forever, no
// matter how many times calibration is toggled on/off across the log's
// history.
func (s *Service) SetConfidenceCalibrator(c *ConfidenceCalibrator) { s.confidenceCalibrator = c }

// SetEscalationCalibrator installs the calibrator consumed by escalation
// routing (ShouldEscalate's calibrated closure) — deliberately a SEPARATE
// setter from SetConfidenceCalibrator (display): display-only, routing-only,
// and both are all valid operator states, each driven by its own GF_ flag in
// main. The Service itself has no flag knowledge — main decides which
// setters to call.
func (s *Service) SetEscalationCalibrator(c *ConfidenceCalibrator) { s.escalationCalibrator = c }

// semanticVerifierApproves reports whether the repaired LLM output keeps
// enough of the original's meaning to be diffed into suggestions. Fails
// OPEN: no verifier configured, identical text, or a verifier error all
// approve — the gate only ever blocks on a confident low-similarity score.
func (s *Service) semanticVerifierApproves(ctx context.Context, original, repaired string) bool {
	if s.semVerifier == nil || s.semThreshold <= 0 || repaired == original {
		return true
	}
	sim, err := s.semVerifier.Similarity(ctx, original, repaired)
	if err != nil {
		s.log.Warn("semantic verifier failed; passing LLM output through", "err", err)
		return true
	}
	if sim < s.semThreshold {
		s.log.Warn("semantic verifier discarded LLM rewrite",
			"similarity", sim, "threshold", s.semThreshold)
		return false
	}
	return true
}

// SetNBest enables Task 8 N-best LLM sampling (GF_LLM_NBEST): n is the
// number of candidate completions requested per escalation/LLM-only call
// (only takes effect at >= 2 — see tryNBestEscalation / tryNBestLLMOnly's
// gate), temperature is the sampling temperature used for those N-best
// candidate prompts only (the legacy single-candidate path's prompt
// temperature is never touched).
//
// main.go calls this only when cfg.LLMNBest >= 2 AND the configured LLM
// client implements NBestLLMClient (checked once at wiring time, logging a
// Warn on failure instead of calling this). Calling it unconditionally
// would still be safe: every call site re-checks both `nbestN >= 2` and the
// NBestLLMClient type assertion per request, so an n < 2 or a
// non-NBestLLMClient configuration is a harmless no-op that falls through
// to the legacy path.
func (s *Service) SetNBest(n int, temperature float64) {
	s.nbestN = n
	s.nbestTemperature = temperature
}

// SetMergeFastEditsMode selects the escalation result composition (see the
// MergeFastEdits* constants). Optional; zero value = legacy replace semantics.
func (s *Service) SetMergeFastEditsMode(mode string) { s.mergeFastEditsMode = mode }

// SetFastHintsEnabled toggles the GF_FAST_HINTS spike: when true and the LLM
// is escalated to, Harper's SPELLING candidates are appended to the chat
// system prompt as arbitration hints. Default false (zero value) so the
// existing eval baseline is unchanged. SPIKE — keep/revert is gated on the
// full cold golden eval. Hints are deterministic per sentence (depend only
// on the fast-path output of the original text), so the sentence-cache key
// (which hashes only Build(req).System, not the rendered-with-hints prompt)
// stays consistent and a flag toggle does not invalidate the cache. The
// empty/all-invalid hints branch is byte-identical to Build(req).
func (s *Service) SetFastHintsEnabled(on bool) { s.fastHintsEnabled = on }

// SetToneDefaultBackend sets the GF_TONE_* default backend (nil => fall back to
// the rephrase default, then s.llm). Resolution reuses the rephrase factory.
func (s *Service) SetToneDefaultBackend(b *RephraseBackend) { s.toneDefaultBackend = b }

// SetToneCache enables the per-text-unit tone cache with the given capacity
// (0 disables). Mirrors the sentence cache wiring.
func (s *Service) SetToneCache(size int) { s.toneCache = newToneCache(size) }

// SetToneConfig sets the enabled gate and the field-path min-chars floor.
func (s *Service) SetToneConfig(enabled bool, minChars int) {
	s.toneEnabled = enabled
	s.toneMinChars = minChars
}

// ToneEnabled reports whether the /tone endpoint is enabled.
func (s *Service) ToneEnabled() bool { return s.toneEnabled }

// SetCompleteEnabled sets the /complete endpoint gate.
func (s *Service) SetCompleteEnabled(enabled bool) { s.completeEnabled = enabled }

// SetCompleteCache enables the per-source+text completion cache with the given
// capacity (0 disables). Mirrors the tone cache wiring.
func (s *Service) SetCompleteCache(size int) { s.completeCache = newCompleteCache(size) }

// SetCompleteTemperature sets the default completion sampling temperature.
func (s *Service) SetCompleteTemperature(t float64) { s.completeTemperature = t }

// CompleteEnabled reports whether the /complete endpoint is enabled.
func (s *Service) CompleteEnabled() bool { return s.completeEnabled }

// SetThesaurus injects the loaded Moby thesaurus. nil is a valid value —
// it disables synonyms without removing the route, mirroring the
// SetDictionary pattern (so the wiring order in main can be linear and
// the dataset being absent at deploy time is a no-op, not a crash).
func (s *Service) SetThesaurus(th *thesaurus.Thesaurus) { s.thesaurus = th }

// SetSynonymsConfig sets the GF_SYNONYMS_ENABLED gate. The thesaurus
// is set separately via SetThesaurus; this flag only controls whether
// the /synonyms endpoint returns a payload.
func (s *Service) SetSynonymsConfig(enabled bool) { s.synonymsEnabled = enabled }

// SynonymsEnabled reports whether the /synonyms endpoint is wired to
// return a non-empty payload.
func (s *Service) SynonymsEnabled() bool { return s.synonymsEnabled }

// Synonyms returns up to 8 case-insensitive synonyms for word from the
// loaded Moby thesaurus. Returns nil for unknown words, a disabled
// feature, or a nil thesaurus — the handler maps all of these to an
// empty JSON array so the response shape is uniform. Errors from the
// lookup are propagated (today the lookup is in-memory and cannot
// fail, but the contract leaves the door open for an out-of-process
// backend later).
func (s *Service) Synonyms(_ context.Context, word string) ([]string, error) {
	if !s.synonymsEnabled {
		return nil, nil
	}
	return s.thesaurus.Lookup(word), nil
}

// spellingHints filters fast-path suggestions down to the CategorySpelling
// entries that the LLM should see as arbitration hints. Other categories
// (grammar, punctuation, style) are not a candidate-fix list and would
// confuse the arbitration prompt. Order is preserved (callers may have
// ordered by confidence DESC); the prompt builder caps the rendered count.
func spellingHints(fast []Suggestion) []Suggestion {
	var out []Suggestion
	for _, sg := range fast {
		if sg.Category == CategorySpelling {
			out = append(out, sg)
		}
	}
	return out
}

// escalationPrompt selects the prompt handed to the LLM in the escalation
// branch. Default: Build(req) (the legacy baseline, byte-identical to
// pre-spike behaviour). GF_FAST_HINTS spike: BuildWithSpellingHints with
// the SPELLING-category fast edits as arbitration hints. The empty/GRMR-
// native branch in the prompt builder keeps the output byte-identical to
// Build(req), so toggling the flag on a no-spelling / GRMR-native input
// does not change the prompt or the sentence-cache key.
func (s *Service) escalationPrompt(req Request, fast []Suggestion) Prompt {
	if s.fastHintsEnabled {
		return s.pb.BuildWithSpellingHints(req, spellingHints(fast))
	}
	return s.pb.Build(req)
}

// Correct runs the full pipeline and returns suggestions. It never mutates
// the text. Fast corrector errors and LLM escalation errors are best-effort
// and do not surface to the caller; we always return what we have.
//
// Behaviour by configuration:
//   - len(s.fast) == 0  : legacy LLM-only mode. Always call the LLM.
//   - fast correctors configured : run them, then escalate to the LLM
//     per EscalationPolicy.ShouldEscalate. Low-GECToR-confidence or long
//     input triggers escalation; high-confidence short input is served
//     from the fast path alone.
//
// When req.Picky is true, an additional best-effort style pass runs AFTER
// grammar on BOTH paths and is merged into the result with category="style".
// Finalize (log + tag + score) runs exactly once on the COMBINED set, so
// /signal can reference style suggestions and the logged Event.Suggestion
// reflects the full rewrite.
//
// Sentence path (SetSentenceCache + len(segs) >= 2): split the input into
// sentences, run the single-text pipeline per sentence, serve unchanged
// sentences from the in-process LRU cache, then shift sentence-relative
// spans to whole-text offsets and finalize ONCE on the combined set. The
// truncation guard and the LLM-only error contract both move into
// correctOnce so they apply per-sentence; the aggregate error contract
// ("all N sentences failed" — only surfaces when every single one failed)
// preserves the LLM-only mode's behaviour at the request boundary.
func (s *Service) Correct(ctx context.Context, req Request) (Correction, error) {
	terseChat := s.terseChatFilter && !chatHasTerminalPunctuation(req.Text)
	segs := SegmentSentences(req.Text)
	// The per-segment dispatch is decoupled from the cache. The per-segment
	// loop below no-ops the cache when it is nil (sentenceCache.get/add both
	// guard on a nil receiver), so it is safe to run with the cache disabled
	// — each segment is just recomputed. The whole-text fallback is reserved
	// for the single-segment case (len(segs) < 2), where segmenting would
	// not save any work and the legacy whole-text path is faster.
	if len(segs) < 2 {
		if s.skipsSentence(req.Text) {
			return s.finalize(ctx, req, correctionCandidates{})
		}
		// Singleflight-dedup keyed the same way as the sentence cache (see
		// the sf field doc): concurrent identical whole-text misses (e.g.
		// two clients hammering /correct with the same unmodified field, or
		// a debounce race) share one correctOnce call. There is no LRU here
		// (the whole-text path has never populated the sentence cache — a
		// single-segment input wouldn't benefit from segmenting), just the
		// in-flight collapse. Every piggybacking caller gets the SAME
		// underlying slice back, so it is copied before finalize (finalize
		// tags IDs into the slice in place — sharing it across callers would
		// race and cross-contaminate their edit IDs).
		// Context is whatever the caller's req arrived with — always "" for
		// every current caller (REST/gRPC never set it; only the segment loop
		// below populates it, on a PER-SEGMENT sreq copy, never on this req).
		// Task 6, GF_LLM_SENTENCE_CONTEXT: pinned by
		// TestServiceSentenceContextWholeTextPathStaysEmpty.
		key := s.sentenceRequestKey(req)
		v, err, shared := s.sf.Do(key, func() (any, error) {
			return s.correctOnce(ctx, req, terseChat)
		})
		if err != nil {
			return Correction{}, err
		}
		all := v.(correctionCandidates)
		if shared {
			atomic.AddUint64(&s.sfDedupCount, 1)
			all = all.clone()
		}
		return s.finalize(ctx, req, all)
	}

	// Sentence path: check each sentence independently, serving unchanged
	// sentences from the cache. Per-sentence errors are best-effort (logged,
	// sentence skipped) UNLESS every sentence failed — then surface one error
	// so the LLM-only mode keeps its error contract.
	var all correctionCandidates
	failures := 0
	var lastErr error
	// Remove skipped sentences first, so that they are not context for the LLM or part of a cache key.
	segs = slices.DeleteFunc(segs, func(seg SentenceSegment) bool {
		return s.skipsSentence(req.Text[seg.Start:seg.End])
	})
	for i, seg := range segs {
		sentence := req.Text[seg.Start:seg.End]
		sreq := Request{Text: sentence, Source: req.Source, Picky: req.Picky, Advisory: req.Advisory}
		// Task 6 (GF_LLM_SENTENCE_CONTEXT): populate the NEW sreq copy only —
		// req (the caller's Request) is never mutated. Off (the default)
		// leaves sreq.Context "" exactly as before this change.
		if s.sentenceContext {
			sreq.Context = neighborContext(req.Text, segs, i)
		}
		key := s.sentenceRequestKey(sreq)
		// The same sentence can occur in messages with different punctuation.
		if terseChat {
			key += ":terse-chat"
		}
		sugs, hit := s.sentenceCache.get(key)
		if !hit {
			// Singleflight-dedup: concurrent requests racing on the SAME
			// unresolved sentence (common while a user is mid-edit and
			// several clients/tabs re-check the same paragraph) share one
			// correctOnce call instead of each paying the fast-path+LLM
			// cost. See the sf field doc for the sharing/copy contract.
			v, err, shared := s.sf.Do(key, func() (any, error) {
				return s.correctOnce(ctx, sreq, terseChat)
			})
			if err != nil {
				failures++
				lastErr = err
				s.log.Warn("sentence check failed; skipping sentence", "err", err)
				continue
			}
			sugs = v.(correctionCandidates)
			if shared {
				atomic.AddUint64(&s.sfDedupCount, 1)
				sugs = sugs.clone()
			}
			s.sentenceCache.add(key, sugs)
		}
		for _, segmentSuggestions := range slices.Concat(
			[][]Suggestion{sugs.suggestions, sugs.capitalizations, sugs.advisoryCandidates},
			sugs.fastPathSuggestionsBySegment, sugs.chatFilteredSuggestionsBySegment,
		) {
			for i := range segmentSuggestions {
				segmentSuggestions[i].Span.Start += seg.Start
				segmentSuggestions[i].Span.End += seg.Start
			}
		}
		all.suggestions = append(all.suggestions, sugs.suggestions...)
		all.capitalizations = append(all.capitalizations, sugs.capitalizations...)
		all.advisoryCandidates = append(all.advisoryCandidates, sugs.advisoryCandidates...)
		all.fastPathSuggestionsBySegment = append(all.fastPathSuggestionsBySegment, sugs.fastPathSuggestionsBySegment...)
		all.chatFilteredSuggestionsBySegment = append(all.chatFilteredSuggestionsBySegment, sugs.chatFilteredSuggestionsBySegment...)
	}
	if failures == len(segs) && lastErr != nil {
		return Correction{}, fmt.Errorf("all %d sentences failed: %w", failures, lastErr)
	}
	return s.finalize(ctx, req, all)
}

// correctOnce runs the full single-text pipeline (fast path, escalation with
// the truncation guard, optional picky style pass) for one unit of text and
// returns raw suggestions. It does NOT log or tag — the caller finalizes
// exactly once per request (sentence path: once on the COMBINED set).
func (s *Service) correctOnce(ctx context.Context, req Request, terseChat bool) (correctionCandidates, error) {
	if len(s.fast) == 0 {
		all, err := s.llmOnlySuggestions(ctx, req)
		if err != nil {
			return correctionCandidates{}, err
		}
		if req.Picky {
			all = s.appendStyleSuggestions(ctx, req, all)
		}
		return correctionCandidates{suggestions: all}, nil
	}
	fastCandidates := s.runFast(ctx, req)
	fast := fastCandidates.suggestions
	all := fast

	var calibrated func(Suggestion) (float64, bool)
	if s.escalationCalibrator != nil {
		calibrated = func(sg Suggestion) (float64, bool) {
			return s.escalationCalibrator.Calibrated(sg.Model, sg.Category, sg.Confidence)
		}
	}
	escalate := s.llm != nil && s.policy.ShouldEscalate(req.Text, fast, calibrated)
	mergeInFinalize := s.chatFilters || s.longerWords != nil
	var raw []Suggestion
	if mergeInFinalize || terseChat {
		raw = fastCandidates.fastPathSuggestionsBySegment[0]
		if terseChat {
			raw = s.filterFastPathTerseChat(req, raw)
			fastCandidates.fastPathSuggestionsBySegment[0] = raw
		}
		// Keep the candidates for this sentence. The text around the sentence
		// can change the chat filter result and the last word on a cache hit.
		if mergeInFinalize && !escalate && (!req.Picky || s.llm == nil) {
			fastCandidates.suggestions = nil
			return fastCandidates, nil
		}
		if s.chatFilters {
			raw = s.newFastPathChatContext(req).filter(raw)
		}
		fast = mergeSuggestions(raw)
		all = fast
	}
	keepsFast := true
	if escalate {
		// Feed the LLM the ORIGINAL text, not the fast-path-corrected text.
		// Sequential refinement locked in confident-wrong fast edits the LLM
		// could not revert (GECToR "dogs runs"->"ran", "two mouses"->"mice
		// running"). A capable instruct model corrects the original better
		// than it repairs a corrupted intermediate (spike 2026-06-08: golden
		// residuals fixed 7/7 vs 5/7, 0 clean regressions). We diff the LLM
		// output against the ORIGINAL, so fast-path suggestions are advisory
		// only on escalation. Safe for both model families (chat + GRMR-native
		// both correct raw text).
		if merged, approved, ok := s.tryNBestEscalation(ctx, req, fast); ok {
			// Task 8 (GF_LLM_NBEST): a genuine N-best majority vote (or a
			// verifier-rejected one — mirrors the single-candidate rejection
			// by returning `fast` unchanged) replaces the whole single-
			// candidate arm below. See tryNBestEscalation's doc for the
			// short-subset condition that makes ok=false instead, falling
			// through to the legacy single-candidate call below.
			all, keepsFast = merged, !approved
		} else {
			llmText, err := s.llm.Complete(ctx, s.escalationPrompt(req, fast))
			switch {
			case err != nil:
				s.log.Warn("llm escalation failed; using fast path", "err", err)
			case suspiciouslyTruncated(req.Text, strings.TrimSpace(llmText)):
				// Defense-in-depth behind the client-level finish_reason check:
				// a backend that doesn't report truncation (or any failure mode
				// returning a fraction of the input) must not reach the diff,
				// which would convert the missing tail into mass deletions.
				s.log.Warn("llm output suspiciously short; using fast path",
					"original_bytes", len(req.Text), "llm_bytes", len(strings.TrimSpace(llmText)))
			default:
				// Diff the LLM output, then re-attach Harper's spelling/punctuation
				// categories onto overlapping edits (the diff is otherwise all
				// CategoryGrammar). Display-only; does not change applied text.
				// The over-edit repair chain runs FIRST (text-level, see
				// overedit.go) so a fused wanted+unwanted edit is fixed before
				// the diff splits it into suggestions.
				corrected := strings.TrimSpace(llmText)
				if req.Context != "" {
					// Task 6 echo defense: a non-compliant chat model can echo the
					// Context envelope's "Correct this text:" marker line (and
					// everything before it) instead of returning only the
					// corrected sentence. Only relevant when THIS request actually
					// carried a Context block — stripContextEcho is a no-op
					// (byte-identical) on ordinary output, but skipping the call
					// entirely when Context == "" keeps the legacy path from
					// paying for a scan it can never need.
					corrected = stripContextEcho(corrected)
				}
				repaired := s.repairOverEdits(req.Text, corrected)
				// Deterministic a/an article fix: applied after over-edit repair
				// and before diffing so silent-h corrections ("a honest"→"an
				// honest") are emitted even when the LLM misses them. Text-level
				// on purpose — mirrors the overedit chain pattern. Gated on
				// GF_ARTICLE_FIX (default true; see article.go).
				if s.articleFix {
					repaired = applyArticleFixes(repaired)
				}
				// Semantic-verifier gate: a verified low-similarity rewrite is a
				// catastrophic failure mode (rare but observed — the LLM returns
				// an unrelated sentence on edge inputs). On rejection the fast-
				// path suggestion set is preserved (all stays at `fast`) and
				// execution falls through to the picky style pass below — the
				// rejection never short-circuits the request.
				if s.semanticVerifierApproves(ctx, req.Text, repaired) {
					keepsFast = false
					all = propagateFastCategories(diffToSuggestions(req.Text, repaired), fast)
					// Merge-not-replace spike (GF_MERGE_FAST_EDITS): append fast
					// edits the LLM did not contradict. Off by default — replace
					// semantics above are the measured baseline.
					all = s.mergeNonConflictingFastEdits(req.Text, all, fast)
				}
			}
		}
	}

	if req.Picky {
		all = s.appendStyleSuggestions(ctx, req, all)
	}

	result := correctionCandidates{
		suggestions: all, capitalizations: fastCandidates.capitalizations, advisoryCandidates: fastCandidates.advisoryCandidates,
	}
	if keepsFast && s.longerWords != nil {
		result.suggestions = slices.Clone(all[len(fast):]) // the style edits
		result.chatFilteredSuggestionsBySegment = [][]Suggestion{raw}
	}
	return result, nil
}

// appendStyleSuggestions runs the best-effort style pass on top of the
// grammar suggestions and returns the merged slice. Behaviour:
//   - GRMR-native (BuildStyle returns empty User): no-op, grammar returned
//     unchanged. Picky-mode is a chat-model feature; the native format is
//     correction-tuned.
//   - Style LLM error: logged at Warn, grammar returned unchanged. Style
//     is a layer ON TOP of grammar; it must never fail the request.
//   - If grammar and style spans overlap, keep the grammar edit. An insertion
//     can conflict at the start or end of a replacement span because clients
//     widen insertions before they apply them.
//   - Style-vs-style overlaps are also deduped (first-by-span-start wins).
//
// The function is pure except for the LLM call and the log; safe to invoke
// from either the LLM-only path or the fast-path-with-escalation path.
func (s *Service) appendStyleSuggestions(ctx context.Context, req Request, grammar []Suggestion) []Suggestion {
	if s.llm == nil {
		return grammar
	}
	p := s.pb.BuildStyle(req)
	if p.User == "" {
		// GRMR-native no-op signal. Picky is a no-op on GRMR-native.
		return grammar
	}
	out, err := s.llm.Complete(ctx, p)
	if err != nil {
		s.log.Warn("style pass failed; grammar only", "err", err)
		return grammar
	}
	if suspiciouslyTruncated(req.Text, strings.TrimSpace(out)) {
		// Truncated style output would diff into style-category mass
		// deletions. Style is best-effort — drop it, keep grammar.
		s.log.Warn("style output suspiciously short; grammar only",
			"original_bytes", len(req.Text), "llm_bytes", len(strings.TrimSpace(out)))
		return grammar
	}
	styled := diffToSuggestionsCategory(req.Text, strings.TrimSpace(out), CategoryStyle)

	var surviving []Suggestion
	for _, ss := range styled {
		conflictsWithGrammar := false
		for _, gs := range grammar {
			if suggestionSpansConflict(gs.Span, ss.Span) {
				conflictsWithGrammar = true
				break
			}
		}
		if conflictsWithGrammar {
			continue
		}
		// Style-vs-style dedup: drop if it overlaps a previously-kept
		// style suggestion (the one with the earlier span start wins,
		// since diffToSuggestions emits ascending-span-start).
		dup := false
		for _, kept := range surviving {
			if overlaps(kept.Span, ss.Span) {
				dup = true
				break
			}
		}
		if !dup {
			surviving = append(surviving, ss)
		}
	}

	if len(surviving) == 0 {
		return grammar
	}
	return append(grammar, surviving...)
}

// llmOnlySuggestions is the no-fast-path branch: call the LLM, diff to
// grammar suggestions, return them WITHOUT logging. The caller (Correct)
// appends any picky style suggestions and finalizes exactly once.
//
// Returning raw suggestions (not a Correction) keeps the SINGLE finalize
// invariant: every request must log and tag exactly one combined set
// (grammar + optional style), so /signal can reference style suggestions
// and the logged Event.Suggestion reflects the full rewrite.
func (s *Service) llmOnlySuggestions(ctx context.Context, req Request) ([]Suggestion, error) {
	if merged, ok := s.tryNBestLLMOnly(ctx, req); ok {
		// Task 8 (GF_LLM_NBEST): a genuine N-best majority vote — or a
		// verifier-rejected one, which mirrors the single-candidate
		// rejection by returning nil — replaces the whole single-candidate
		// call below. See tryNBestLLMOnly's doc for the short-subset
		// condition that makes ok=false instead, falling through to the
		// legacy single-candidate call.
		return merged, nil
	}
	corrected, err := s.llm.Complete(ctx, s.pb.Build(req))
	if err != nil {
		return nil, fmt.Errorf("llm complete: %w", err)
	}
	corrected = strings.TrimSpace(corrected)
	if suspiciouslyTruncated(req.Text, corrected) {
		// No fast path to fall back to — surface the truncation as an error
		// rather than diffing it into mass-deletion suggestions.
		return nil, fmt.Errorf("llm output suspiciously short (%d bytes for %d-byte input); discarding",
			len(corrected), len(req.Text))
	}
	if req.Context != "" {
		// Task 6 echo defense — see the mirroring comment in correctOnce.
		corrected = stripContextEcho(corrected)
	}
	corrected = s.repairOverEdits(req.Text, corrected)
	// Semantic-verifier gate: on the LLM-only branch there is no fast-path
	// set to fall back on, so rejection yields an empty grammar result
	// (mirroring the existing "no edit needed" baseline). The caller still
	// runs the picky style pass — the rejection does NOT short-circuit.
	if !s.semanticVerifierApproves(ctx, req.Text, corrected) {
		return nil, nil
	}
	return diffToSuggestions(req.Text, corrected), nil
}

// minOriginalLenForTruncationGuard is the input size below which the
// suspiciously-short check is skipped: tiny inputs can legitimately halve
// (e.g. deleting a repeated word in a 3-word fragment), and truncation only
// occurs on inputs long enough to exhaust a token budget.
const minOriginalLenForTruncationGuard = 200

// suspiciouslyTruncated reports whether the LLM output is so much shorter
// than the original that it is more plausibly a truncated/failed generation
// than a real correction. Grammar corrections preserve nearly all content;
// even aggressive edits rarely halve a non-trivial text. Defense-in-depth
// behind the transport-level finish_reason/stop_reason checks (verified
// data-loss bug 2026-06-10: a truncated completion diffed into a 3,591-byte
// deletion suggestion).
//
// Empty output for text that is not empty is always a failed generation,
// at all lengths. A reasoning model that puts all of its output in the
// reasoning channel gives empty content with finish_reason "stop". A diff
// of that empty content is one suggestion that deletes all of the text.
func suspiciouslyTruncated(original, corrected string) bool {
	if strings.TrimSpace(corrected) == "" && strings.TrimSpace(original) != "" {
		return true
	}
	return len(original) >= minOriginalLenForTruncationGuard && len(corrected) < len(original)/2
}

// contextEchoMarker is the exact line prompt.Builder.Build's Context envelope
// puts immediately before the text to correct (see its "Correct this text:"
// line). A non-compliant chat model can echo this line — and everything
// before it, i.e. the whole Context block — instead of returning only the
// corrected sentence; stripContextEcho (below) defends against that.
const contextEchoMarker = "Correct this text:"

// stripContextEcho defends against an LLM echoing the Context envelope's
// marker line (see contextEchoMarker) instead of returning ONLY the
// corrected sentence. Only called when the originating request carried a
// non-empty Context (see correctOnce / llmOnlySuggestions) — ordinary
// (context-less) output never reaches this function.
//
// FULL-LINE anchored: a line matches only when its ENTIRE trimmed content
// equals the marker. A legitimate sentence that merely CONTAINS the phrase
// mid-line (e.g. quoted inside prose) must NOT trigger a strip — that text
// is content, not an echoed envelope line. When one or more marker lines are
// found, everything AFTER the LAST one is returned, trimmed (an LLM that
// echoes the marker more than once still leaves the actual correction after
// the final occurrence). No marker line -> output returned unchanged.
func stripContextEcho(output string) string {
	lines := strings.Split(output, "\n")
	lastMarker := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == contextEchoMarker {
			lastMarker = i
		}
	}
	if lastMarker < 0 {
		return output
	}
	return strings.TrimSpace(strings.Join(lines[lastMarker+1:], "\n"))
}

// repairLLMCandidate applies the FULL text-level repair chain to ONE raw
// N-best LLM candidate, mirroring the single-candidate path step for step:
// trim -> truncation guard (reject) -> stripContextEcho (only when
// req.Context != "") -> repairOverEdits -> optional applyArticleFixes.
// articleFix selects whether the caller's path applies the article fix
// (true only for the correctOnce escalation arm — llmOnlySuggestions never
// calls applyArticleFixes on its single-candidate path either, see that
// function's body). Returns ("", false) when the candidate fails the
// truncation guard; the caller drops it from the vote (and, transitively,
// from the short-subset count).
func (s *Service) repairLLMCandidate(req Request, raw string, articleFix bool) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if suspiciouslyTruncated(req.Text, trimmed) {
		return "", false
	}
	corrected := trimmed
	if req.Context != "" {
		// Task 6 echo defense — see the mirroring comment in correctOnce.
		corrected = stripContextEcho(corrected)
	}
	repaired := s.repairOverEdits(req.Text, corrected)
	if articleFix && s.articleFix {
		repaired = applyArticleFixes(repaired)
	}
	return repaired, true
}

// nbestSemanticVerifierApproves mirrors semanticVerifierApproves for a
// merged N-best suggestion set: the verifier compares two whole texts, not
// a suggestion list, so this reconstructs the highest-vote text by applying
// every kept edit to the original (Suggestion.Apply, last-to-first by span
// — same order applyAll uses, so earlier byte offsets stay valid as later
// spans are replaced) and scores THAT single reconstruction. An empty merge
// (every candidate agreed no edit was needed) reduces to original==original,
// which semanticVerifierApproves already fast-paths to true.
func (s *Service) nbestSemanticVerifierApproves(ctx context.Context, original string, merged []Suggestion) bool {
	return s.semanticVerifierApproves(ctx, original, applyAll(original, merged))
}

// tryNBestEscalation is the correctOnce escalation arm's Task 8 (GF_LLM_NBEST)
// gate. Returns (nil, false, false) whenever N-best is not in play for this call —
// s.nbestN < 2, the configured LLM does not implement NBestLLMClient, or the
// SHORT-SUBSET FALLBACK below fires — in every such case the caller falls
// through to the legacy single-candidate Complete call unchanged. Returns
// (suggestions, approved, true) once N-best has fully handled the request: either a
// genuine majority-vote merge (propagated through the same fast-category
// attachment and merge-not-replace step the single-candidate path applies),
// or `fast` unchanged when the semantic-verifier gate rejects the merged
// reconstruction (mirroring the single-candidate rejection exactly).
//
// SHORT-SUBSET FALLBACK (load-bearing): when fewer than s.nbestN candidates
// survive CompleteN + the per-candidate repair chain's truncation guard,
// voting over the shrunken set would silently degrade to an overconfident
// single high-temperature sample instead of a genuine majority — so this
// spends ONE more request at temperature 0 (the ordinary deterministic
// path) rather than trusting a vote that never reached quorum-worthy
// participation. A CompleteN transport error is the extreme case (0
// candidates) and falls into the exact same branch.
func (s *Service) tryNBestEscalation(ctx context.Context, req Request, fast []Suggestion) (suggestions []Suggestion, approved, ok bool) {
	client, ok := s.llm.(NBestLLMClient)
	if s.nbestN < 2 || !ok {
		return nil, false, false
	}
	p := s.escalationPrompt(req, fast)
	p.Temperature = s.nbestTemperature
	raw, err := client.CompleteN(ctx, p, s.nbestN)
	if err != nil {
		s.log.Warn("llm n-best escalation completion failed; falling back to a single temperature-0 call", "err", err)
		raw = nil
	}
	repaired := make([]string, 0, len(raw))
	for _, cand := range raw {
		fixed, kept := s.repairLLMCandidate(req, cand, true /* articleFix: escalation arm applies it */)
		if kept {
			repaired = append(repaired, fixed)
		}
	}
	if len(repaired) < s.nbestN {
		return nil, false, false
	}
	merged := MajorityEdits(req.Text, repaired, diffToSuggestions)
	if !s.nbestSemanticVerifierApproves(ctx, req.Text, merged) {
		return fast, false, true // mirrors the single-candidate rejection: all stays at `fast`
	}
	all := propagateFastCategories(merged, fast)
	all = s.mergeNonConflictingFastEdits(req.Text, all, fast)
	return all, true, true
}

// tryNBestLLMOnly is llmOnlySuggestions's Task 8 (GF_LLM_NBEST) gate —
// mirrors tryNBestEscalation exactly, minus the fast-category propagation
// and merge-not-replace step (the LLM-only branch has no fast-path set to
// propagate categories from or merge with). articleFix is always false
// here: llmOnlySuggestions's single-candidate path never calls
// applyArticleFixes either (see its body), so the N-best path stays
// consistent with it. See tryNBestEscalation's doc for the full gate/
// short-subset-fallback contract, which applies identically here.
func (s *Service) tryNBestLLMOnly(ctx context.Context, req Request) ([]Suggestion, bool) {
	client, ok := s.llm.(NBestLLMClient)
	if s.nbestN < 2 || !ok {
		return nil, false
	}
	p := s.pb.Build(req)
	p.Temperature = s.nbestTemperature
	raw, err := client.CompleteN(ctx, p, s.nbestN)
	if err != nil {
		s.log.Warn("llm n-best completion failed; falling back to a single temperature-0 call", "err", err)
		raw = nil
	}
	repaired := make([]string, 0, len(raw))
	for _, cand := range raw {
		fixed, kept := s.repairLLMCandidate(req, cand, false /* articleFix: NOT applied on the llm-only path */)
		if kept {
			repaired = append(repaired, fixed)
		}
	}
	if len(repaired) < s.nbestN {
		return nil, false
	}
	merged := MajorityEdits(req.Text, repaired, diffToSuggestions)
	if !s.nbestSemanticVerifierApproves(ctx, req.Text, merged) {
		return nil, true // mirrors llmOnlySuggestions's rejection: nil suggestions, no error
	}
	return merged, true
}

// finalize logs the combined correction (best-effort) and tags every
// returned suggestion with the logged id.
func (s *Service) finalize(ctx context.Context, req Request, candidates correctionCandidates) (Correction, error) {
	all := candidates.suggestions
	var chat *fastPathChatContext
	if s.chatFilters {
		chat = s.newFastPathChatContext(req)
	}
	noise := s.newSpellingNoiseFilter(req)
	for _, segmentSuggestions := range candidates.fastPathSuggestionsBySegment {
		if chat != nil {
			segmentSuggestions = chat.filter(segmentSuggestions)
		}
		all = append(all, mergeSuggestions(noise.dropUnfinishedGECToR(segmentSuggestions))...)
	}
	for _, segmentSuggestions := range candidates.chatFilteredSuggestionsBySegment {
		merged := mergeSuggestions(noise.dropUnfinishedGECToR(segmentSuggestions))
		// A Harper edit that comes back can conflict with a style edit. The grammar edit stays.
		all = filterSuggestions(all, func(style Suggestion) bool {
			return style.Category == CategoryStyle && slices.ContainsFunc(merged, func(edit Suggestion) bool {
				return suggestionSpansConflict(edit.Span, style.Span)
			})
		})
		all = append(all, merged...)
	}
	// The store refuses all of the event when one edit span is out of range
	// or divides a UTF-8 rune. Remove these suggestions first: a bad span
	// must not win a conflict in the dedup step below, because then the
	// correct suggestion that it replaced is also lost. The correct
	// suggestions keep the feedback IDs that the store gives.
	all = s.dropInvalidSpans(req.Text, all)
	// Drop single-word edits whose span text is in the user-dictionary
	// allowlist. The allowlist guards against the LLM re-flagging a word
	// the user has explicitly added (the LLM was not given the dictionary
	// on escalation). A larger edit that merely contains the word is
	// kept — only single dictionary words are suppressed.
	if s.allowlist != nil && len(all) > 0 {
		all = s.dropAllowlisted(req.Text, all)
	}
	// A rejection has the replacement that the user saw, thus repair the suggested words first.
	all = noise.repairFixes(all)
	// Drop suggestions matching the user's rejected personalization
	// pairs. Hardens the prompt-level "Do NOT change" lines against LLM
	// non-compliance: if the user has rejected "setup"->"set up" three
	// or more times, the suggestion is dropped deterministically at
	// finalize (the prompt-level line is best-effort and the LLM may
	// still produce it). Suppression is context-blind at the word-pair
	// level (a rejected pair suppresses that edit in EVERY sentence) —
	// intended semantics mirroring the prompt-level "Do NOT change"
	// line it hardens; sentence-scoped suppression was considered and
	// deferred until word-level over-suppression shows up as a real
	// failure mode in the live deploy.
	if s.rejectSuppressor != nil && len(all) > 0 {
		all = s.dropRejected(ctx, req.Text, all)
	}
	// applyAll (used for the logged Event.Suggestion) and clients both
	// assume suggestions are ordered by ascending Span.Start so that
	// last-to-first application keeps earlier byte offsets valid. The
	// grammar-only paths already produce sorted output (mergeSuggestions
	// sorts by span start), so this sort is a no-op for them. The picky
	// style pass appends style edits after grammar edits, which can break
	// the order (a style span earlier than a grammar span) and corrupt
	// the logged combined text and any client that re-applies the result.
	// Sort once here so the precondition is GUARANTEED for every caller,
	// not just the grammar-only path. Stable so equal-start suggestions
	// keep their relative order.
	sort.SliceStable(all, func(i, j int) bool {
		return all[i].Span.Start < all[j].Span.Start
	})
	all = deduplicateFinalizeSuggestions(all)
	// Remove a hidden capitalization before the pair step. A pair replaces the punctuation edit,
	// which is on an earlier word and must stay.
	if caps := noise.filter(candidates.capitalizations); len(caps) > 0 {
		if s.allowlist != nil {
			caps = s.dropAllowlisted(req.Text, caps)
		}
		var rejectJoint func(Suggestion) bool
		if s.rejectSuppressor != nil {
			caps = s.dropRejected(ctx, req.Text, caps)
			rejectJoint = func(joint Suggestion) bool {
				return s.suggestionRejected(ctx, req.Text, joint)
			}
		}
		all = pairFastPathCapitalizations(req.Text, all, caps, chat, rejectJoint)
	}
	normal := all
	all = s.appendAdvisorySuggestions(ctx, req.Text, normal, candidates.advisoryCandidates, chat)
	if s.autoVocabulary != nil {
		// The sentence cache must not retain a decision that a later accept can change.
		normal, all = s.autoVocabulary.filter(req.Text, normal, all, noise.userFixes)
	}
	normal, all = noise.filter(normal), noise.filter(all)
	result := Correction{Original: req.Text, Suggestions: all, Score: score(req.Text, normal)}
	if len(all) == 0 {
		return result, nil
	}
	edits := make([]EditRecord, len(all))
	for i, sg := range all {
		original := ""
		if sg.Span.Validate(len(req.Text)) == nil {
			original = req.Text[sg.Span.Start:sg.Span.End]
		}
		edits[i] = EditRecord{
			SpanStart:         sg.Span.Start,
			SpanEnd:           sg.Span.End,
			Original:          original,
			Replacement:       sg.Replacement,
			ListedReplacement: sg.ListedReplacement,
			Model:             sg.Model,
			Category:          sg.Category,
			RuleID:            sg.RuleID,
			Confidence:        sg.Confidence,
			Advisory:          sg.Applyable != nil && !*sg.Applyable,
		}
	}
	_, editIDs, err := s.store.LogCorrection(ctx, Event{
		Source:     req.Source,
		Original:   req.Text,
		Suggestion: applyAll(req.Text, normal),
		Model:      dominantModel(all),
		BaseModel:  s.baseModel,
		Edits:      edits,
	})
	if err != nil {
		s.log.Error("log correction failed", "err", err)
	} else {
		for i := range result.Suggestions {
			if i < len(editIDs) {
				result.Suggestions[i].ID = editIDs[i]
			}
		}
	}
	// Calibrate DISPLAY confidence only, AFTER the LogCorrection call above
	// (edits[i].Confidence carried the RAW value into the store, win or
	// lose). See SetConfidenceCalibrator for why the ordering is
	// load-bearing (the logged edit row must stay the model-native ground
	// truth, never the calibrator's own output — otherwise the calibrator
	// would eventually be reading a snapshot built from its own past
	// output). ok=false (cold snapshot, unknown bucket, or too few samples)
	// keeps the raw confidence untouched.
	if s.confidenceCalibrator != nil {
		for i := range result.Suggestions {
			sg := &result.Suggestions[i]
			if calibrated, ok := s.confidenceCalibrator.Calibrated(sg.Model, sg.Category, sg.Confidence); ok {
				sg.Confidence = calibrated
			}
		}
	}
	return result, nil
}

// deduplicateFinalizeSuggestions preserves the first suggestion for each exact
// edit. Zero-width edits need boundary conflict handling because clients widen
// them onto an adjacent character before applying, giving an insertion a
// footprint that its empty bridge span does not express.
func deduplicateFinalizeSuggestions(suggestions []Suggestion) []Suggestion {
	type suggestionKey struct {
		start       int
		end         int
		replacement string
	}

	seen := make(map[suggestionKey]struct{}, len(suggestions))
	kept := make([]Suggestion, 0, len(suggestions))
	for _, suggestion := range suggestions {
		key := suggestionKey{
			start:       suggestion.Span.Start,
			end:         suggestion.Span.End,
			replacement: suggestion.Replacement,
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		conflicts := false
		for _, earlier := range kept {
			if zeroWidthSuggestionsConflict(earlier.Span, suggestion.Span) {
				conflicts = true
				break
			}
		}
		if conflicts {
			continue
		}
		seen[key] = struct{}{}
		kept = append(kept, suggestion)
	}
	return kept
}

func suggestionSpansConflict(first, second Span) bool {
	return overlaps(first, second) || zeroWidthSuggestionsConflict(first, second)
}

func zeroWidthSuggestionsConflict(first, second Span) bool {
	firstZeroWidth := first.Start == first.End
	secondZeroWidth := second.Start == second.End
	if firstZeroWidth && secondZeroWidth {
		return first.Start == second.Start
	}
	if firstZeroWidth {
		return first.Start == second.Start || first.Start == second.End
	}
	if secondZeroWidth {
		return second.Start == first.Start || second.Start == first.End
	}
	return false
}

// runFast invokes every fast corrector CONCURRENTLY (one goroutine per
// corrector — the Harper-vs-GECToR overlap-within-a-request quick win) and
// returns the deduped/merged result. Corrector errors AND panics are
// best-effort: logged and skipped, exactly mirroring the historical serial
// contract (one bad corrector never blocks or takes down the others).
//
// Concurrency does NOT change the output. mergeSuggestions's greedy
// confidence-DESC dedup (routing.go) only cares about the SET of
// suggestions plus, for tie-breaking, the ORDER they were concatenated in —
// never wall-clock completion order. runFastConcurrent collects each
// corrector's post-processed slice into a results array INDEXED by the
// corrector's position in s.fast, and this function concatenates those
// slices in that same index order before merging: byte-identical to the old
// "for _, c := range s.fast { raw = append(raw, sugs...) }" loop regardless
// of which corrector's goroutine happens to finish first. The correctors'
// own internal mutexes (gector.GECToR.mu, harperffi's equivalent) still
// serialize inference ACROSS requests — this win is purely the two
// correctors' inference overlapping WITHIN one request.
func (s *Service) runFast(ctx context.Context, req Request) correctionCandidates {
	if len(s.fast) == 0 {
		return correctionCandidates{}
	}
	repair := func(sugs []Suggestion) []Suggestion {
		// Repair Harper's irregular-plural possessive misfires before merging.
		// Applied per-corrector so the fix fires on Harper's slice before
		// GECToR suggestions are appended (safe: GECToR never emits
		// CategorySpelling, so the filter is a no-op for GECToR output).
		sugs = repairIrregularPluralPossessive(s.irregularPluralFix, sugs)
		if !s.capitalizationFix || s.pairedCapitalization == nil {
			// Leave paired capitalization candidates for the collection step.
			sugs = dropMidSentenceCapitalization(s.capitalizationFix, req.Text, sugs)
		}
		return sugs
	}
	results, done := s.runFastConcurrent(ctx, req, repair)
	var raw, capitalizations []Suggestion
	var gectorCompleted bool
	for i := range results {
		<-done[i]
		if s.fastPathSpellingFilter && results[i].completed && s.fast[i].Name() == ModelGECToR {
			gectorCompleted = true
		}
		suggestions := results[i].suggestions
		if s.capitalizationFix && s.pairedCapitalization != nil {
			capitalizations = append(capitalizations, s.pairedCapitalization.collectMidSentenceCapitalizations(req.Text, suggestions)...)
			suggestions = dropMidSentenceCapitalization(true, req.Text, suggestions)
		}
		raw = append(raw, suggestions...)
	}
	raw, advisories := partitionFastSuggestions(req, raw)
	if !req.Advisory && gectorCompleted {
		raw = filterAmbiguousHarperSpelling(req.Text, raw)
	}
	result := correctionCandidates{
		suggestions: mergeSuggestions(raw), capitalizations: capitalizations, advisoryCandidates: advisories,
	}
	if s.chatFilters || s.terseChatFilter || s.longerWords != nil {
		result.fastPathSuggestionsBySegment = [][]Suggestion{raw}
	}
	return result
}

type fastCorrectorResult struct {
	suggestions []Suggestion
	completed   bool
}

// runFastConcurrent launches one goroutine per configured fast corrector and
// returns a same-length results slice plus one completion channel per index.
// Callers MUST read results[i] only after receiving from done[i] — the
// channel close happens-after the write, so the standard Go
// channel-close-as-a-signal rule gives a data-race-free handoff even though
// every element is written by a different goroutine. Consuming done[] in
// ASCENDING index order (as both runFast and runFastIncremental do) is what
// makes the result deterministic: goroutines run concurrently, but the
// caller only ever observes them in the fixed s.fast configuration order.
//
// repair is the caller-specific per-corrector post-processing step (runFast
// runs the full repair chain; runFastIncremental's streaming preview runs a
// lighter one — see their respective callers) applied to each corrector's
// raw output before it is stored.
//
// Each goroutine's corrector call (and its repair step) is wrapped in its
// own recover() so a panicking corrector cannot take down the request or
// any sibling corrector's goroutine — the same best-effort posture the
// serial loop already gave errors, extended to panics because concurrent
// goroutines cannot rely on the caller's stack to catch one for them.
func (s *Service) runFastConcurrent(ctx context.Context, req Request, repair func([]Suggestion) []Suggestion) ([]fastCorrectorResult, []chan struct{}) {
	n := len(s.fast)
	results := make([]fastCorrectorResult, n)
	done := make([]chan struct{}, n)
	for i := range done {
		done[i] = make(chan struct{})
	}
	for i, c := range s.fast {
		go func(i int, c Corrector) {
			defer close(done[i])
			func() {
				defer func() {
					if r := recover(); r != nil {
						s.log.Warn("fast corrector panicked; skipping", "model", c.Name(), "panic", r)
					}
				}()
				sugs, err := c.Correct(ctx, req)
				if err != nil {
					s.log.Warn("fast corrector failed", "model", c.Name(), "err", err)
					return
				}
				sugs = s.dropLowConfidenceGECToR(req, sugs)
				// Remove bad spans before the merge. Otherwise a bad span can
				// win a merge or style conflict against a correct suggestion.
				results[i] = fastCorrectorResult{suggestions: repair(s.dropInvalidSpans(req.Text, sugs)), completed: true}
			}()
		}(i, c)
	}
	return results, done
}

// CorrectStaged runs the staged pipeline for streaming transports (SSE):
// it computes a fast-path-only PREVIEW (no logging, no edit IDs), hands it
// to onFast incrementally — once per fast corrector as each completes — then
// runs the full Correct pipeline UNCHANGED and returns its result. Each
// onFast call receives the accumulated suggestions from all correctors that
// have completed so far, so the client sees progressively refined previews
// (Harper results first, then Harper+GECToR combined). An empty accumulated
// preview still invokes onFast after the last corrector so clients can clear
// stale state. A nil onFast degrades to plain Correct. The preview applies
// the user-dictionary allowlist (dictionary words must not flash underlines)
// but is NOT logged — /signal cannot reference preview suggestions (IDs are
// zero; clients treat each frame as display-only). Cost: the fast correctors
// run twice per staged request (~10-40ms), the deliberate trade that keeps
// the eval-gated Correct pipeline untouched.
func (s *Service) CorrectStaged(ctx context.Context, req Request, onFast func(Correction)) (Correction, error) {
	if onFast != nil {
		s.runFastIncremental(ctx, req, onFast)
	}
	return s.Correct(ctx, req)
}

// runFastIncremental invokes onFast once per fast corrector, passing the
// accumulated suggestions from all correctors completed so far. When there
// are no fast correctors, onFast is still called once with an empty preview
// so clients can clear stale state. The allowlist is applied to the
// accumulated set before each emission so dictionary words never flash.
func (s *Service) runFastIncremental(ctx context.Context, req Request, onFast func(Correction)) {
	skipped, skipsAll := s.skippedSentences(req.Text)
	if len(s.fast) == 0 || skipsAll {
		// No engine runs: emit one empty frame so clients clear stale state.
		onFast(Correction{Original: req.Text, Score: score(req.Text, nil)})
		return
	}
	// Every corrector's inference runs CONCURRENTLY (same runFastConcurrent
	// helper as runFast), but the onFast callbacks are still emitted in
	// ASCENDING s.fast order, one per corrector, exactly as the old serial
	// loop did — done[i] blocks until corrector i has actually finished, so
	// a slow corrector at index 0 still gates emission of frame 0 even
	// though a faster corrector at index 1 may have already finished in the
	// background. This preserves BOTH the deterministic "Harper preview,
	// then Harper+GECToR combined" frame sequence AND the latency win (the
	// two correctors' inference overlaps instead of running back-to-back).
	repair := func(sugs []Suggestion) []Suggestion {
		// Mirror runFast: repair irregular-plural possessive misfires before
		// accumulating so the streaming first frame is also correct.
		return dropSuggestionsInSentences(repairIrregularPluralPossessive(s.irregularPluralFix, sugs), skipped)
	}
	results, done := s.runFastConcurrent(ctx, req, repair)
	var accumulated []Suggestion
	var gectorCompleted bool
	terseChat := s.terseChatFilter && !chatHasTerminalPunctuation(req.Text)
	var chat *fastPathChatContext
	if s.chatFilters {
		chat = s.newFastPathChatContext(req)
	}
	for i := range results {
		<-done[i]
		suggestions := results[i].suggestions
		if s.capitalizationFix && s.pairedCapitalization != nil {
			// Keep these edits out of the preview because the LLM can replace them.
			suggestions = dropMidSentenceCapitalization(true, req.Text, suggestions)
		}
		if chat != nil && !s.fastPathSpellingFilter && !req.Advisory {
			suggestions = chat.filter(suggestions)
		}
		accumulated = append(accumulated, suggestions...)
		candidates, advisories := partitionFastSuggestions(req, accumulated)
		if s.fastPathSpellingFilter {
			// Use only the engines in this frame. The Harper-only frame can
			// show a spelling edit that the GECToR frame drops.
			if results[i].completed && s.fast[i].Name() == ModelGECToR {
				gectorCompleted = true
			}
			if !req.Advisory && gectorCompleted {
				candidates = filterAmbiguousHarperSpelling(req.Text, candidates)
			}
		}
		if chat != nil && (s.fastPathSpellingFilter || req.Advisory) {
			candidates = chat.filter(candidates)
		}
		if terseChat {
			candidates = s.filterFastPathTerseChat(req, candidates)
		}
		noise := s.newSpellingNoiseFilter(req)
		preview := mergeSuggestions(noise.dropUnfinishedGECToR(candidates))
		if s.allowlist != nil && len(preview) > 0 {
			preview = s.dropAllowlisted(req.Text, preview)
		}
		preview = noise.repairFixes(preview)
		combined := s.appendAdvisorySuggestions(ctx, req.Text, preview, advisories, chat)
		if s.autoVocabulary != nil {
			preview, combined = s.autoVocabulary.filter(req.Text, preview, combined, noise.userFixes)
		}
		preview, combined = noise.filter(preview), noise.filter(combined)
		onFast(Correction{Original: req.Text, Suggestions: combined, Score: score(req.Text, preview)})
	}
}

// Signal records a user reaction to a logged edit.
func (s *Service) Signal(ctx context.Context, editID int64, signal Signal, appliedReplacement *string) error {
	switch signal {
	case SignalAccepted, SignalRejected, SignalIgnored:
	default:
		return fmt.Errorf("invalid signal %q", signal)
	}
	if s.autoVocabulary != nil && signal == SignalAccepted {
		return s.autoVocabulary.recordAccept(ctx, editID, appliedReplacement)
	}
	return s.store.LogSignal(ctx, editID, signal, appliedReplacement)
}

// CountCorrections exposes the store count for /stats.
func (s *Service) CountCorrections(ctx context.Context) (int64, error) {
	return s.store.CountCorrections(ctx)
}

// CountSignals exposes the store's edit-signal aggregate for /stats.
func (s *Service) CountSignals(ctx context.Context) (SignalCounts, error) {
	return s.store.CountSignals(ctx)
}

// SignalRates exposes the store's per-(model, category) accept/reject
// tallies for /stats — the operator instrument for the calibrator's
// minimum-sample prerequisite.
func (s *Service) SignalRates(ctx context.Context) ([]SignalRate, error) {
	return s.store.SignalRates(ctx)
}

// CountStatsExtended exposes the retention field block (top_issues, streak,
// words_this_week) for /stats. The store computes the per-category
// histogram, the consecutive-day streak, and the 7d word sum from the
// corrections + edits tables; this pass-through just makes it reachable
// from the REST layer. `now` is the reference time the store uses for the
// streak (today) and the 7d window — production passes time.Now(), tests
// pin to a synthetic date.
func (s *Service) CountStatsExtended(ctx context.Context, now time.Time) (StatsExtended, error) {
	return s.store.CountStatsExtended(ctx, now)
}

// Rephrase asks the LLM to rewrite req.Text for clarity/fluency. It is
// LLM-only (no fast path; rephrase is a chat-model feature and GRMR-V3's
// native format is correction-tuned). Unlike Correct, this method:
//   - surfaces LLM errors to the caller (no best-effort fallback);
//   - does NOT log to the store (rephrase has no signal lifecycle / is not a
//     grammar suggestion to accept-or-reject).
//
// Backend resolution: req.Override (if set AND factory injected) -> configured
// default rephrase backend (if set AND factory injected) -> s.llm. When
// Alternatives>0 the LLM is called up to min(req.Alternatives, 5) times; the
// first non-empty response is the primary, the rest (de-duped) are
// Alternatives. Deterministic backends collapse to 1 variant; acceptable.
func (s *Service) Rephrase(ctx context.Context, req RephraseRequest) (RephraseResult, error) {
	client := s.llm
	switch {
	case req.Override != nil && s.rephraseFactory != nil:
		c, err := s.rephraseFactory(*req.Override)
		if err != nil {
			return RephraseResult{}, fmt.Errorf("rephrase: build override backend: %w", err)
		}
		client = c
	case s.rephraseDefaultBackend != nil && s.rephraseFactory != nil:
		c, err := s.rephraseFactory(*s.rephraseDefaultBackend)
		if err != nil {
			return RephraseResult{}, fmt.Errorf("rephrase: build default backend: %w", err)
		}
		client = c
	}
	if client == nil {
		return RephraseResult{}, fmt.Errorf("rephrase requires an llm backend")
	}
	n := req.Alternatives
	if n < 1 {
		n = 1
	}
	if n > 5 {
		n = 5
	}
	prompt := s.pb.BuildRephrase(req)
	variants := make([]string, 0, n)
	seen := make(map[string]struct{}, n)
	for i := 0; i < n; i++ {
		out, err := client.Complete(ctx, prompt)
		if err != nil {
			if i == 0 {
				return RephraseResult{}, fmt.Errorf("rephrase: llm complete: %w", err)
			}
			break // best-effort for extra variants
		}
		v := strings.TrimSpace(out)
		if _, dup := seen[v]; dup || v == "" {
			continue
		}
		seen[v] = struct{}{}
		variants = append(variants, v)
	}
	if len(variants) == 0 {
		return RephraseResult{}, fmt.Errorf("rephrase: llm returned no text")
	}
	return RephraseResult{
		Original:     req.Text,
		Rephrased:    variants[0],
		Alternatives: variants[1:],
	}, nil
}

// AnalyzeTone detects the tone of req.Text. LLM-only; backend resolution:
// req.Override -> tone default (GF_TONE_*) -> rephrase default (GF_REPHRASE_*)
// -> s.llm, all built via the rephrase factory. Tone is advisory: backend/parse
// failures yield empty tags, never an error (unlike Rephrase). Results are
// cached per text-unit. "field" analyzes the whole text (subject to
// ToneMinChars); "sentence" segments via SegmentSentences and analyzes each
// segment, returning per-sentence spans + the aggregated field-level tags.
func (s *Service) AnalyzeTone(ctx context.Context, req ToneRequest) (ToneResult, error) {
	if !s.toneEnabled {
		return ToneResult{Tags: []ToneTag{}}, nil
	}
	client := s.llm
	modelKey := s.baseModel
	switch {
	case req.Override != nil && s.rephraseFactory != nil:
		c, err := s.rephraseFactory(*req.Override)
		if err != nil {
			return ToneResult{}, fmt.Errorf("tone: build override backend: %w", err)
		}
		client, modelKey = c, req.Override.Model
	case s.toneDefaultBackend != nil && s.rephraseFactory != nil:
		c, err := s.rephraseFactory(*s.toneDefaultBackend)
		if err != nil {
			return ToneResult{}, fmt.Errorf("tone: build tone backend: %w", err)
		}
		client, modelKey = c, s.toneDefaultBackend.Model
	case s.rephraseDefaultBackend != nil && s.rephraseFactory != nil:
		c, err := s.rephraseFactory(*s.rephraseDefaultBackend)
		if err != nil {
			return ToneResult{}, fmt.Errorf("tone: build rephrase backend: %w", err)
		}
		client, modelKey = c, s.rephraseDefaultBackend.Model
	}
	if client == nil {
		return ToneResult{}, fmt.Errorf("tone requires an llm backend")
	}
	if req.Granularity == ToneGranularitySentence {
		res := s.analyzeToneSentences(ctx, client, modelKey, req.Text)
		s.logTone(ctx, req.Text, res.Tags, req.Source)
		return res, nil
	}
	if s.toneMinChars > 0 && len(req.Text) < s.toneMinChars {
		return ToneResult{Tags: []ToneTag{}}, nil
	}
	tags := s.toneTagsFor(ctx, client, modelKey, req.Text)
	s.logTone(ctx, req.Text, tags, req.Source)
	return ToneResult{Tags: tags}, nil
}

// logTone best-effort records a tone event (never fails the request). The
// store is optional in tests; when nil, the call is a no-op. Errors are
// logged at Warn so a transient store hiccup degrades to "no signal" rather
// than failing the /tone response.
func (s *Service) logTone(ctx context.Context, text string, tags []ToneTag, src Source) {
	if s.store == nil {
		return
	}
	if err := s.store.LogTone(ctx, ToneEvent{
		TextHash: toneCacheKey("", text), // hash of text only (model-agnostic id)
		Tags:     tags,
		Source:   src,
	}); err != nil {
		s.log.Warn("tone: log signal", "err", err)
	}
}

// toneTagsFor returns the tags for one text unit (cache + soft-error policy).
func (s *Service) toneTagsFor(ctx context.Context, client LLMClient, modelKey, text string) []ToneTag {
	if strings.TrimSpace(text) == "" {
		return []ToneTag{}
	}
	key := toneCacheKey(modelKey, text)
	if cached, ok := s.toneCache.get(key); ok {
		return cached
	}
	prompt := s.pb.BuildTone(ToneRequest{Text: text})
	if prompt.User == "" { // GRMR-native skip signal
		return []ToneTag{}
	}
	out, err := client.Complete(ctx, prompt)
	if err != nil {
		s.log.Warn("tone: llm complete", "err", err)
		return []ToneTag{}
	}
	tags, err := parseToneTags(out)
	if err != nil {
		s.log.Warn("tone: parse", "err", err)
		return []ToneTag{}
	}
	if tags == nil {
		tags = []ToneTag{}
	}
	s.toneCache.add(key, tags)
	return tags
}

// analyzeToneSentences segments text and analyzes each sentence (cached),
// returning per-sentence spans + the aggregated field-level tags.
func (s *Service) analyzeToneSentences(ctx context.Context, client LLMClient, modelKey, text string) ToneResult {
	segs := SegmentSentences(text)
	sentences := make([]ToneSentence, 0, len(segs))
	for _, seg := range segs {
		tags := s.toneTagsFor(ctx, client, modelKey, text[seg.Start:seg.End])
		sentences = append(sentences, ToneSentence{Start: seg.Start, End: seg.End, Tags: tags})
	}
	return ToneResult{Tags: aggregateToneTags(sentences), Sentences: sentences}
}

// aggregateToneTags unions per-sentence tags, keeping the max confidence per
// tag (first-seen order), for the field-level readout on a sentence request.
func aggregateToneTags(sentences []ToneSentence) []ToneTag {
	best := make(map[string]float64)
	order := make([]string, 0)
	for _, sent := range sentences {
		for _, t := range sent.Tags {
			c, ok := best[t.Tag]
			if !ok {
				order = append(order, t.Tag)
			}
			if !ok || t.Confidence > c {
				best[t.Tag] = t.Confidence
			}
		}
	}
	out := make([]ToneTag, 0, len(order))
	for _, tag := range order {
		out = append(out, ToneTag{Tag: tag, Confidence: best[tag]})
	}
	return out
}

// applyAll applies suggestions last-to-first so earlier byte offsets stay
// valid as later (higher) spans are replaced.
func applyAll(text string, sugs []Suggestion) string {
	out := text
	for i := len(sugs) - 1; i >= 0; i-- {
		out = sugs[i].Apply(out)
	}
	return out
}

// repairOverEdits runs the over-edit rule chain over the LLM output. Pure
// string repair: each rule reverts its over-edit class toward the original
// or returns the text unchanged. Each rule that actually changes the text
// increments its firing counter (see overEditFirings / CacheMetrics).
func (s *Service) repairOverEdits(original, corrected string) string {
	for i, rule := range s.overEditRules {
		before := corrected
		corrected = rule.Repair(original, corrected)
		if corrected != before {
			atomic.AddUint64(&s.overEditFirings[i], 1)
		}
	}
	return corrected
}

// mergeNonConflictingFastEdits implements the merge-not-replace escalation
// composition (GF_MERGE_FAST_EDITS spike): fast-path edits that do not
// CONFLICT with any LLM edit are appended to the LLM result. The LLM stays
// authoritative wherever it edited. Conflict granularity depends on mode:
//   - gector/all: closed-interval SPAN overlap (a touching span counts) —
//     a zero-width fast insertion at the boundary of an LLM edit would
//     otherwise double-apply the same insertion.
//   - gector-word/all-word: whitespace-delimited WORD zones (see
//     wordZonesConflict) — the LLM owns every word it touched, and a
//     zero-width insertion claims both flanking words.
//
// The gector* modes merge only GECToR edits (the structural-recall
// hypothesis); the all* modes also merge Harper edits. Returns llm
// unchanged in MergeFastEditsOff mode. text is the same text the spans
// index into (the per-sentence request text on the sentence path). The
// caller's finalize sorts the combined set by span start, so append order
// is irrelevant.
func (s *Service) mergeNonConflictingFastEdits(text string, llm, fast []Suggestion) []Suggestion {
	if s.mergeFastEditsMode == MergeFastEditsOff || len(fast) == 0 {
		return llm
	}
	gectorOnly := s.mergeFastEditsMode == MergeFastEditsGECToR ||
		s.mergeFastEditsMode == MergeFastEditsGECToRWord
	wordZones := s.mergeFastEditsMode == MergeFastEditsGECToRWord ||
		s.mergeFastEditsMode == MergeFastEditsAllWord
	out := llm
	for _, f := range fast {
		if gectorOnly && f.Model != ModelGECToR {
			continue
		}
		conflict := false
		for _, l := range llm {
			if wordZones {
				conflict = wordZonesConflict(text, l.Span, f.Span)
			} else {
				conflict = spansConflict(l.Span, f.Span)
			}
			if conflict {
				break
			}
		}
		if !conflict {
			out = append(out, f)
		}
	}
	return out
}

// spansConflict is the closed-interval overlap used by the merge: spans
// conflict when they overlap OR touch (shared boundary). Stricter than
// overlaps() on purpose — see mergeNonConflictingFastEdits.
func spansConflict(a, b Span) bool { return a.Start <= b.End && b.Start <= a.End }

// wordZonesConflict reports whether two edits collide at WORD granularity:
// each span is widened to the whitespace-delimited word boundaries it
// touches (a zero-width insertion first claims one byte on each side, so
// an insertion between two words claims BOTH — the measured "listen to to
// me" double-insertion class conflicts here even though the raw spans
// don't touch). Invalid spans conflict unconditionally: an edit the rest
// of the pipeline treats as suspect must never be merged in. The one-byte
// widening can land mid-rune on multibyte text; ExpandToWordBoundaries
// walks byte-wise over non-space runes, so the zone only ever gets WIDER —
// a conservative failure mode (more conflicts, fewer merges).
func wordZonesConflict(text string, a, b Span) bool {
	if a.Validate(len(text)) != nil || b.Validate(len(text)) != nil {
		return true
	}
	za := wordZone(text, a)
	zb := wordZone(text, b)
	return za.Start < zb.End && zb.Start < za.End
}

// wordZone widens a span to the word boundaries it touches; a zero-width
// insertion claims one byte on each side first so it belongs to both
// flanking words. Caller validates the span.
func wordZone(text string, sp Span) Span {
	start, end := sp.Start, sp.End
	if start == end {
		if start > 0 {
			start--
		}
		if end < len(text) {
			end++
		}
	}
	ws, we := ExpandToWordBoundaries(text, start, end)
	return Span{Start: ws, End: we}
}

// dominantModel returns the most-frequent Model in sugs. On a tie, ModelLLM
// wins (the LLM is the authoritative source when it ran). Returns "" for
// empty input.
func dominantModel(sugs []Suggestion) Model {
	if len(sugs) == 0 {
		return ""
	}
	counts := make(map[Model]int, len(sugs))
	for _, s := range sugs {
		counts[s.Model]++
	}
	var best Model
	bestN := -1
	for m, n := range counts {
		if n > bestN || (n == bestN && m == ModelLLM) {
			best, bestN = m, n
		}
	}
	return best
}

// score is a coarse 0-100 quality score: fewer/smaller edits => higher score.
func score(original string, suggestions []Suggestion) int {
	if len(suggestions) == 0 {
		return 100
	}
	changed := 0
	for _, s := range suggestions {
		changed += (s.Span.End - s.Span.Start) + len(s.Replacement)
	}
	sc := 100 - (changed*100)/(2*len(original)+1)
	if sc < 0 {
		sc = 0
	}
	return sc
}

// dropInvalidSpans removes each suggestion that has a byte span out of range,
// an inverted span, or a span that starts or ends in a UTF-8 rune.
// The store uses the same rule and refuses all of the event for one such span.
func (s *Service) dropInvalidSpans(text string, sugs []Suggestion) []Suggestion {
	out := sugs[:0:0]
	for _, sg := range sugs {
		if sg.Span.ValidateText(text) == nil {
			out = append(out, sg)
			continue
		}
		s.log.Warn("dropped suggestion with invalid span",
			"start", sg.Span.Start, "end", sg.Span.End, "text_len", len(text), "model", sg.Model)
	}
	return out
}

// dropAllowlisted removes suggestions whose edit falls ENTIRELY within
// allowlisted words (case-insensitive): a single dictionary word, or several
// separated by whitespace — the LLM can merge two adjacent unknown words into
// one edit (verified live), and after the user adds both words that merged
// edit must not be re-emitted. The diff TRIMS the edit's common prefix/suffix,
// so the raw span often covers word FRAGMENTS (verified live: a rewrite of
// two dictionary words sharing a leading/trailing letter); the span is first
// expanded to the surrounding whitespace word boundaries so the fragments
// resolve to the real words. An edit whose expanded text contains ANY
// non-allowlisted token (including punctuation glued to a dictionary word) is
// kept — it is still a real correction. Zero-width spans (pure insertions)
// are never suppressed. `finalize` removes suggestions with invalid spans
// before it applies this filter.
func (s *Service) dropAllowlisted(text string, sugs []Suggestion) []Suggestion {
	out := make([]Suggestion, 0, len(sugs))
	for _, sg := range sugs {
		if sg.Span.Validate(len(text)) == nil && sg.Span.End > sg.Span.Start {
			word := withoutDeletedSpace(text, sg.Span, sg.Replacement)
			wordStart, wordEnd := ExpandToWordBoundaries(text, word.Start, word.End)
			if allTokensAllowlisted(text[wordStart:wordEnd], s.allowlist) {
				continue
			}
		}
		out = append(out, sg)
	}
	return out
}

func (s *Service) dropRejected(ctx context.Context, text string, sugs []Suggestion) []Suggestion {
	out := make([]Suggestion, 0, len(sugs))
	for _, sg := range sugs {
		if !s.suggestionRejected(ctx, text, sg) {
			out = append(out, sg)
		}
	}
	return out
}

// Use the same word boundaries as the store to get the same key.
func (s *Service) suggestionRejected(ctx context.Context, text string, sg Suggestion) bool {
	if sg.Span.Validate(len(text)) != nil {
		return false
	}
	pairOriginal, pairSuggestion := WordPair(text, sg.Span, sg.Replacement)
	return s.rejectSuppressor.Suppressed(ctx, pairOriginal, pairSuggestion)
}

// WordPair gives the full words before and after an edit. The store and the
// rejection filter use this pair as a key, so it must not contain the word next
// to a deleted word.
func WordPair(text string, span Span, replacement string) (string, string) {
	span = withoutDeletedSpace(text, span, replacement)
	start, end := ExpandToWordBoundaries(text, span.Start, span.End)
	return text[start:end], text[start:span.Start] + replacement + text[span.End:end]
}

// withoutDeletedSpace removes the space that the span of a deleted word includes.
// It is before the word, or after it at the start of the text or of a line.
func withoutDeletedSpace(text string, span Span, replacement string) Span {
	if replacement != "" || span.End-span.Start < 2 {
		return span
	}
	if text[span.Start] == ' ' {
		span.Start++
	} else if text[span.End-1] == ' ' {
		span.End--
	}
	return span
}

// ExpandToWordBoundaries widens a byte span to the surrounding whitespace-
// delimited word boundaries: start walks back to the rune after the previous
// whitespace (or 0), end walks forward to the rune before the next whitespace
// (or len(text)). UTF-8-safe (rune-wise decoding in both directions).
//
// Exported because the store layer reuses it to reconstruct word-level
// personalisation pairs from the span-level diff fragments the corrector
// logs (see store.SQLite.PersonalizationExamples). One concept, one name.
func ExpandToWordBoundaries(text string, start, end int) (int, int) {
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:start])
		if unicode.IsSpace(r) {
			break
		}
		start -= size
	}
	for end < len(text) {
		r, size := utf8.DecodeRuneInString(text[end:])
		if unicode.IsSpace(r) {
			break
		}
		end += size
	}
	return start, end
}

// allTokensAllowlisted reports whether spanText splits (on whitespace) into
// one or more tokens that are ALL in the allowlist. Empty span text (a pure
// insertion) is never suppressed — there is no word to have allowlisted.
func allTokensAllowlisted(spanText string, allowlist WordAllowlist) bool {
	tokens := strings.Fields(spanText)
	if len(tokens) == 0 {
		return false
	}
	for _, token := range tokens {
		if !allowlist.Contains(token) {
			return false
		}
	}
	return true
}
