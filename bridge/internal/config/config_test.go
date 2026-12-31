package config

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/grammarforge/bridge/internal/correction"
)

func TestFastPathPairedCapitalizationConfig(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		flag, confidence string
		enabled          bool
		minimum          float64
	}{
		{"", "", false, .85},
		{"false", "0.3", false, .3},
		{"true", "0", true, 0},
		{"true", "1", true, 1},
		{"true", "-0.01", true, .85},
		{"true", "1.01", true, .85},
		{"true", "NaN", true, .85},
		{"true", "+Inf", true, .85},
		{"true", "garbage", true, .85},
	} {
		t.Run(tc.flag+"/"+tc.confidence, func(t *testing.T) {
			settings := map[string]string{
				"GF_FASTPATH_PAIRED_CAPITALIZATION":                tc.flag,
				"GF_FASTPATH_PAIRED_CAPITALIZATION_MIN_CONFIDENCE": tc.confidence,
			}
			cfg := Load(func(key string) (string, bool) {
				value := settings[key]
				return value, value != ""
			})
			require.Equal(t, tc.enabled, cfg.FastPathPairedCapitalization)
			require.Equal(t, tc.minimum, cfg.FastPathPairedCapitalizationMinConfidence)
		})
	}
}

func TestLoadDefaults(t *testing.T) {
	c := Load(func(string) (string, bool) { return "", false })
	if c.RESTAddr != ":8000" {
		t.Errorf("RESTAddr = %q, want :8000", c.RESTAddr)
	}
	if c.LLMBaseURL != "http://llamacpp:8000/v1" {
		t.Errorf("LLMBaseURL = %q, want default", c.LLMBaseURL)
	}
	if c.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want info", c.LogLevel)
	}
}

func TestLoadOverrides(t *testing.T) {
	env := map[string]string{
		"GF_REST_ADDR":    ":9000",
		"GF_LLM_BASE_URL": "http://ollama:11434/v1",
	}
	c := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	if c.RESTAddr != ":9000" {
		t.Errorf("RESTAddr = %q, want :9000", c.RESTAddr)
	}
	if c.LLMBaseURL != "http://ollama:11434/v1" {
		t.Errorf("LLMBaseURL = %q", c.LLMBaseURL)
	}
}

func TestLoadLLMFormatDefault(t *testing.T) {
	c := Load(func(string) (string, bool) { return "", false })
	if c.LLMFormat != "chat_instruct" {
		t.Errorf("LLMFormat = %q, want chat_instruct", c.LLMFormat)
	}
}

func TestFastPathDefaults(t *testing.T) {
	c := Load(func(string) (string, bool) { return "", false })
	if c.GECToRModelDir != "/models/gector" {
		t.Errorf("GECToRModelDir = %q", c.GECToRModelDir)
	}
	if !c.HarperEnabled {
		t.Error("HarperEnabled should default true")
	}
	if c.EscalateMinConfidence <= 0 || c.EscalateMaxSentenceLen <= 0 {
		t.Error("escalation thresholds should have positive defaults")
	}
}

func TestFastPathChatFiltersOptIn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"", false},
		{"false", false},
		{"true", true},
	} {
		cfg := Load(func(key string) (string, bool) {
			return tc.value, key == "GF_FASTPATH_CHAT_FILTERS" && tc.value != ""
		})
		require.Equal(t, tc.want, cfg.FastPathChatFilters)
	}
}

func TestFastPathTerseChatFilterOptIn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"", false},
		{"false", false},
		{"true", true},
	} {
		cfg := Load(func(key string) (string, bool) {
			return tc.value, key == "GF_FASTPATH_TERSE_CHAT_FILTER" && tc.value != ""
		})
		require.Equal(t, tc.want, cfg.FastPathTerseChatFilter)
	}
}

func TestGECToRMinConfidence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value string
		want  float64
	}{
		{"", 0},
		{"0.7", .7},
		{"1", 1},
		{"-0.1", 0},
		{"70", 0},
		{"NaN", 0},
		{"high", 0},
	} {
		cfg := Load(func(key string) (string, bool) {
			return tc.value, key == "GF_GECTOR_MIN_CONFIDENCE" && tc.value != ""
		})
		require.Equal(t, tc.want, cfg.GECToRMinConfidence, tc.value)
	}
}

func TestGECToRChatMinConfidence(t *testing.T) {
	const setting = "GF_GECTOR_CHAT_MIN_CONFIDENCE"
	for _, tc := range []struct {
		value string
		want  correction.GECToRChatLimits
		warns bool
	}{
		{"", nil, false},
		{"replace=0.95,form=0.95,case=0.90,punctuation=off", correction.GECToRChatLimits{
			correction.GECToRReplace: .95, correction.GECToRForm: .95, correction.GECToRCase: .9, correction.GECToRPunctuation: correction.GECToRKindOff,
		}, false},
		{"form=0.85,tense=off", correction.GECToRChatLimits{correction.GECToRForm: .85, correction.GECToRTense: correction.GECToRKindOff}, false},
		{" append = 0 , delete = 1 ", correction.GECToRChatLimits{correction.GECToRAppend: 0, correction.GECToRDelete: 1}, false},
		{"replace=0.95,words=0.9", nil, true},
		{"replace=0.95,form=1.1", nil, true},
		{"replace=-0.1", nil, true},
		{"replace=NaN", nil, true},
		{"replace=high", nil, true},
		{"replace=", nil, true},
		{"replace", nil, true},
		{"replace=0.95,", nil, true},
		{"replace=0.95,replace=0.9", nil, true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			var logs bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })

			cfg := Load(func(key string) (string, bool) { return tc.value, key == setting })

			require.Equal(t, tc.want, cfg.GECToRChatMinConfidence)
			if !tc.warns {
				require.Empty(t, logs.String())
				return
			}
			var line struct{ Level, Setting, Requested, Used string }
			require.NoError(t, json.Unmarshal(logs.Bytes(), &line), "want one log line, got %q", logs.String())
			require.Equal(t, "WARN", line.Level)
			require.Equal(t, setting, line.Setting)
			require.Equal(t, tc.value, line.Requested)
			require.Equal(t, "off", line.Used)
		})
	}
}

func TestAfrikaansSentences(t *testing.T) {
	t.Parallel()
	for value, skip := range map[string]bool{"": true, "skip": true, "SKIP": true, "check": false, "Check": false, "off": true} {
		cfg := Load(func(key string) (string, bool) {
			return value, key == "GF_AFRIKAANS_SENTENCES" && value != ""
		})
		require.Equal(t, skip, cfg.SkipAfrikaansSentences, value)
	}
}

func TestFastPathSpellingFilterOptIn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"", false},
		{"false", false},
		{"true", true},
	} {
		cfg := Load(func(key string) (string, bool) {
			return tc.value, key == "GF_FASTPATH_SPELL_RANKING" && tc.value != ""
		})
		require.Equal(t, tc.want, cfg.FastPathSpellingFilter)
	}
}

func TestSpellingNoiseSettingsOptIn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"", false},
		{"false", false},
		{"true", true},
	} {
		for _, name := range []string{"GF_FASTPATH_SKIP_UNFINISHED_WORD", "GF_FASTPATH_SKIP_NON_PROSE_SPELLING"} {
			cfg := Load(func(key string) (string, bool) {
				return tc.value, key == name && tc.value != ""
			})
			require.Equal(t, tc.want && name == "GF_FASTPATH_SKIP_UNFINISHED_WORD", cfg.FastPathSkipUnfinishedWord)
			require.Equal(t, tc.want && name == "GF_FASTPATH_SKIP_NON_PROSE_SPELLING", cfg.FastPathSkipNonProseSpelling)
		}
	}
}

func TestSkipNameSpellingIsOnByDefault(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]bool{"": true, "true": true, "false": false} {
		cfg := Load(func(key string) (string, bool) {
			return value, key == "GF_FASTPATH_SKIP_NAME_SPELLING" && value != ""
		})
		require.Equal(t, want, cfg.FastPathSkipNameSpelling, "value %q", value)
	}
}

func TestLoad_LLMDefaultsAreLlamaCppGemma(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, "http://llamacpp:8000/v1", cfg.LLMBaseURL)
	require.Equal(t, "gemma-4-E4B-it-qat-Q4_K_XL", cfg.LLMModel)
	require.Equal(t, "chat_instruct", cfg.LLMFormat)
}

func TestLoad_EscalateOnFastEditDefaultsTrue(t *testing.T) {
	// Default ON: the spike showed Harper's fixed 0.95 confidence was letting
	// confident-but-wrong edits bypass the confidence-floor escalation. With
	// EscalateOnFastEdit defaulting true the LLM (on the original) arbitrates.
	// Set GF_ESCALATE_ON_FAST_EDIT=false to opt out.
	cfg := Load(func(string) (string, bool) { return "", false })
	require.True(t, cfg.EscalateOnFastEdit)
}

func TestLoad_EscalateOnFastEditCanDisable(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_ESCALATE_ON_FAST_EDIT" {
			return "false", true
		}
		return "", false
	})
	require.False(t, cfg.EscalateOnFastEdit)
}

func TestLoad_PersonalizationDefaults(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.True(t, cfg.PersonalizationEnabled,
		"PersonalizationEnabled should default true")
	require.Equal(t, 5*time.Minute, cfg.PersonalizationTTL,
		"PersonalizationTTL should default 5m")
}

func TestLoad_PersonalizationDisabledByEnv(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_PERSONALIZATION_ENABLED" {
			return "false", true
		}
		return "", false
	})
	require.False(t, cfg.PersonalizationEnabled)
}

func TestLoad_PersonalizationTTLOverride(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_PERSONALIZATION_TTL" {
			return "30s", true
		}
		return "", false
	})
	require.Equal(t, 30*time.Second, cfg.PersonalizationTTL)
}

func TestLoad_PersonalizationTTLInvalidFallsBackToDefault(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_PERSONALIZATION_TTL" {
			return "not-a-duration", true
		}
		return "", false
	})
	require.Equal(t, 5*time.Minute, cfg.PersonalizationTTL,
		"invalid TTL strings must fall back to the default, not zero or panic")
}

func TestLoad_HarperRuleConfigDefaults(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, "american", cfg.HarperDialect)
	require.Nil(t, cfg.HarperDisabledRules)
	require.Nil(t, cfg.HarperEnabledRules)
	require.Equal(t, 0, cfg.HarperMaxInputLen)
}

func TestLoad_HarperRuleConfigOverrides(t *testing.T) {
	env := map[string]string{
		"GF_HARPER_DIALECT":             "british",
		"GF_HARPER_DISABLED_RULES":      "A, B ,,C",
		"GF_HARPER_CHAT_DISABLED_RULES": "D, E",
		"GF_HARPER_ENABLED_RULES":       " SpellCheck ",
		"GF_HARPER_MAX_INPUT_LEN":       "2048",
	}
	cfg := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.Equal(t, "british", cfg.HarperDialect)
	require.Equal(t, []string{"A", "B", "C"}, cfg.HarperDisabledRules,
		"getCSV must split on comma, trim, and drop empties")
	require.Equal(t, []string{"D", "E"}, cfg.HarperChatDisabledRules)
	require.Equal(t, []string{"SpellCheck"}, cfg.HarperEnabledRules)
	require.Equal(t, 2048, cfg.HarperMaxInputLen)
}

func TestLoad_HarperDisabledRulesEmptyStringIsNil(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_HARPER_DISABLED_RULES" {
			return "", true // present but empty -> nil, not []string{""}
		}
		return "", false
	})
	require.Nil(t, cfg.HarperDisabledRules)
}

func TestLoad_HarperUserDictDefault(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, "/data/user-dict.txt", cfg.HarperUserDictPath,
		"HarperUserDictPath should default to /data/user-dict.txt so the bridge always has a user-dictionary file to watch")
}

func TestLoad_HarperUserDictOverride(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_HARPER_USER_DICT" {
			return "data/user_dictionary.txt", true
		}
		return "", false
	})
	require.Equal(t, "data/user_dictionary.txt", cfg.HarperUserDictPath)
}

func TestLoad_LLMSeedDefaultZero(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, 0, cfg.LLMSeed, "LLMSeed must default to 0 when GF_LLM_SEED is unset")
}

// ---- Phase 1b: LLM retry + circuit breaker knobs ----

func TestLoad_LLMResilienceDefaults(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.True(t, cfg.LLMRetryEnabled, "retry must default ON")
	require.Equal(t, 1, cfg.LLMRetryMaxRetries)
	require.Equal(t, 200*time.Millisecond, cfg.LLMRetryBaseDelay)
	require.Equal(t, 500*time.Millisecond, cfg.LLMRetryMaxDelay)
	require.True(t, cfg.LLMBreakerEnabled, "breaker must default ON")
	require.Equal(t, 5, cfg.LLMBreakerThreshold)
	require.Equal(t, 30*time.Second, cfg.LLMBreakerCooldown)
}

func TestLoad_LLMResilienceOverrides(t *testing.T) {
	env := map[string]string{
		"GF_LLM_RETRY_ENABLED":     "false",
		"GF_LLM_RETRY_MAX_RETRIES": "3",
		"GF_LLM_RETRY_BASE_DELAY":  "50ms",
		"GF_LLM_RETRY_MAX_DELAY":   "1s",
		"GF_LLM_BREAKER_ENABLED":   "false",
		"GF_LLM_BREAKER_THRESHOLD": "10",
		"GF_LLM_BREAKER_COOLDOWN":  "1m",
	}
	cfg := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.False(t, cfg.LLMRetryEnabled)
	require.Equal(t, 3, cfg.LLMRetryMaxRetries)
	require.Equal(t, 50*time.Millisecond, cfg.LLMRetryBaseDelay)
	require.Equal(t, time.Second, cfg.LLMRetryMaxDelay)
	require.False(t, cfg.LLMBreakerEnabled)
	require.Equal(t, 10, cfg.LLMBreakerThreshold)
	require.Equal(t, time.Minute, cfg.LLMBreakerCooldown)
}

func TestLoad_LLMSeedOverride(t *testing.T) {
	env := map[string]string{"GF_LLM_SEED": "123"}
	cfg := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.Equal(t, 123, cfg.LLMSeed)
}

func TestLoadRephraseBackend(t *testing.T) {
	c := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, "", c.RephraseProvider) // default: use the main LLM
	env := map[string]string{
		"GF_REPHRASE_PROVIDER": "anthropic",
		"GF_REPHRASE_BASE_URL": "https://api.anthropic.com",
		"GF_REPHRASE_MODEL":    "claude-x",
		"GF_REPHRASE_API_KEY":  "secret",
	}
	c2 := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.Equal(t, "anthropic", c2.RephraseProvider)
	require.Equal(t, "https://api.anthropic.com", c2.RephraseBaseURL)
	require.Equal(t, "claude-x", c2.RephraseModel)
	require.Equal(t, "secret", c2.RephraseAPIKey)
}

func TestLoad_RetentionDaysDefaults90(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, 90, cfg.RetentionDays,
		"RetentionDays should default to 90 days when GF_RETENTION_DAYS is unset")
}

func TestLoad_RetentionDaysOverride(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_RETENTION_DAYS" {
			return "30", true
		}
		return "", false
	})
	require.Equal(t, 30, cfg.RetentionDays)
}

func TestLoad_RetentionDaysZeroDisablesPruning(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_RETENTION_DAYS" {
			return "0", true
		}
		return "", false
	})
	require.Equal(t, 0, cfg.RetentionDays,
		"GF_RETENTION_DAYS=0 must disable pruning, not keep the 90-day default")
}

func TestLoad_SentenceCacheSizeDefaults2048(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, 2048, cfg.SentenceCacheSize,
		"SentenceCacheSize should default to 2048 entries when GF_SENTENCE_CACHE_SIZE is unset")
}

func TestLoad_SentenceCacheSizeOverride(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_SENTENCE_CACHE_SIZE" {
			return "512", true
		}
		return "", false
	})
	require.Equal(t, 512, cfg.SentenceCacheSize)
}

func TestLoad_SentenceCacheSizeZeroDisables(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_SENTENCE_CACHE_SIZE" {
			return "0", true
		}
		return "", false
	})
	require.Equal(t, 0, cfg.SentenceCacheSize,
		"GF_SENTENCE_CACHE_SIZE=0 must disable the sentence pipeline, not keep the 2048 default")
}

func TestLoad_SkipLLMForSpellingOnlyDefaultFalse(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.False(t, cfg.SkipLLMForSpellingOnly)
}

func TestLoad_SkipLLMForSpellingOnlyOverride(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_SKIP_LLM_FOR_SPELLING_ONLY" {
			return "true", true
		}
		return "", false
	})
	require.True(t, cfg.SkipLLMForSpellingOnly)
}

func TestOverEditFilterDefaultsTrueAndCanBeDisabled(t *testing.T) {
	empty := func(string) (string, bool) { return "", false }
	require.True(t, Load(empty).OverEditFilterEnabled, "default must be enabled")

	off := func(k string) (string, bool) {
		if k == "GF_OVEREDIT_FILTER" {
			return "false", true
		}
		return "", false
	}
	require.False(t, Load(off).OverEditFilterEnabled)
}

func TestArticleFixDefaultsTrueAndCanBeDisabled(t *testing.T) {
	empty := func(string) (string, bool) { return "", false }
	require.True(t, Load(empty).ArticleFixEnabled, "GF_ARTICLE_FIX must default to true")

	off := func(k string) (string, bool) {
		if k == "GF_ARTICLE_FIX" {
			return "false", true
		}
		return "", false
	}
	require.False(t, Load(off).ArticleFixEnabled)
}

func TestMergeFastEditsDefaultsOffAndReadsEnv(t *testing.T) {
	empty := func(string) (string, bool) { return "", false }
	require.Equal(t, "", Load(empty).MergeFastEditsMode, "default must be replace semantics")

	gector := func(k string) (string, bool) {
		if k == "GF_MERGE_FAST_EDITS" {
			return "gector", true
		}
		return "", false
	}
	require.Equal(t, "gector", Load(gector).MergeFastEditsMode)
}

// GF_FAST_HINTS (default off) threads Harper's SPELLING candidates into the
// escalation LLM as arbitration hints. Keep/revert is gated on the full cold
// golden eval — see the spike plan in
// .opencode/plans/2026-06-10-spike-fast-hint-prompt-injection.md. Default
// must be false so the existing eval baseline is unchanged until the
// operator opts in.
func TestFastHintsDefaultsOffAndReadsEnv(t *testing.T) {
	empty := func(string) (string, bool) { return "", false }
	require.False(t, Load(empty).FastHintsEnabled, "default must be off")

	on := func(k string) (string, bool) {
		if k == "GF_FAST_HINTS" {
			return "true", true
		}
		return "", false
	}
	require.True(t, Load(on).FastHintsEnabled)

	off := func(k string) (string, bool) {
		if k == "GF_FAST_HINTS" {
			return "false", true
		}
		return "", false
	}
	require.False(t, Load(off).FastHintsEnabled,
		"GF_FAST_HINTS=false must explicitly disable, not fall through to the default")
}

// Sentence context is off by default to keep adjacent sentences out of the LLM request.
// An explicit `false` value must also keep them out.
func TestLLMSentenceContextDefaultsOffAndReadsEnv(t *testing.T) {
	empty := func(string) (string, bool) { return "", false }
	require.False(t, Load(empty).LLMSentenceContext, "default must be off")

	on := func(k string) (string, bool) {
		if k == "GF_LLM_SENTENCE_CONTEXT" {
			return "true", true
		}
		return "", false
	}
	require.True(t, Load(on).LLMSentenceContext)

	off := func(k string) (string, bool) {
		if k == "GF_LLM_SENTENCE_CONTEXT" {
			return "false", true
		}
		return "", false
	}
	require.False(t, Load(off).LLMSentenceContext,
		"GF_LLM_SENTENCE_CONTEXT=false must explicitly disable, not fall through to the default")
}

func TestLoadCompleteConfig(t *testing.T) {
	// defaults: off
	c := Load(func(string) (string, bool) { return "", false })
	require.False(t, c.CompleteEnabled, "GF_COMPLETE_ENABLED must default to false")

	env := map[string]string{
		"GF_COMPLETE_ENABLED": "true",
	}
	c2 := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.True(t, c2.CompleteEnabled)
}

func TestLoadToneConfig(t *testing.T) {
	// defaults
	c := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, "", c.ToneProvider)
	require.False(t, c.ToneEnabled)
	require.Equal(t, 80, c.ToneMinChars)
	require.Equal(t, 512, c.ToneCacheSize)

	env := map[string]string{
		"GF_TONE_PROVIDER":   "anthropic",
		"GF_TONE_BASE_URL":   "https://api.deepseek.com/anthropic",
		"GF_TONE_MODEL":      "deepseek-v4-flash",
		"GF_TONE_API_KEY":    "secret",
		"GF_TONE_ENABLED":    "true",
		"GF_TONE_MIN_CHARS":  "40",
		"GF_TONE_CACHE_SIZE": "1024",
	}
	c2 := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.Equal(t, "anthropic", c2.ToneProvider)
	require.Equal(t, "https://api.deepseek.com/anthropic", c2.ToneBaseURL)
	require.Equal(t, "deepseek-v4-flash", c2.ToneModel)
	require.Equal(t, "secret", c2.ToneAPIKey)
	require.True(t, c2.ToneEnabled)
	require.Equal(t, 40, c2.ToneMinChars)
	require.Equal(t, 1024, c2.ToneCacheSize)
}

func TestLoad_SemanticVerifierDefaults(t *testing.T) {
	// Config discipline: every new GF_* gate defaults to the legacy behaviour
	// (verifier OFF) so existing deploys are byte-identical until the operator
	// opts in. Enabling is an eval-gated operator action (full cold golden +
	// clean-text FP, both at or below baseline).
	cfg := Load(func(string) (string, bool) { return "", false })
	require.False(t, cfg.SemanticVerifierEnabled,
		"GF_SEMANTIC_VERIFIER must default false")
	require.Equal(t, 0.80, cfg.SemanticVerifierThreshold,
		"GF_SEMANTIC_VERIFIER_THRESHOLD must default 0.80")
	require.Equal(t, "/models/minilm", cfg.SemanticVerifierModelPath,
		"GF_SEMANTIC_VERIFIER_MODEL_PATH must default /models/minilm")
}

func TestLoad_SemanticVerifierOverrides(t *testing.T) {
	env := map[string]string{
		"GF_SEMANTIC_VERIFIER":            "true",
		"GF_SEMANTIC_VERIFIER_THRESHOLD":  "0.65",
		"GF_SEMANTIC_VERIFIER_MODEL_PATH": "/opt/models/minilm",
	}
	cfg := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.True(t, cfg.SemanticVerifierEnabled)
	require.InDelta(t, 0.65, cfg.SemanticVerifierThreshold, 1e-9)
	require.Equal(t, "/opt/models/minilm", cfg.SemanticVerifierModelPath)
}

// Phase-D reject suppression: byte-identical legacy behaviour by default
// (the suppressor is OFF). Operators enable it explicitly via
// GF_REJECT_SUPPRESSION after the Phase-D gates pass; the TTL bounds the
// stale-while-revalidate refresh cadence and is expressed in SECONDS
// (env-friendly integer) rather than the time.Duration string format used
// elsewhere — the "_SECONDS" suffix signals the unit.
func TestLoad_RejectSuppressionDefaults(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.False(t, cfg.RejectSuppressionEnabled,
		"GF_REJECT_SUPPRESSION must default false")
	require.Equal(t, 300*time.Second, cfg.RejectSuppressionTTL,
		"GF_REJECT_SUPPRESSION_TTL_SECONDS must default 300 seconds")
}

func TestAutoVocabularyMinIgnored(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]int{"": 0, "2": 2, "-1": -1, "two": 0} {
		cfg := Load(func(key string) (string, bool) { return value, key == "GF_AUTO_VOCABULARY_MIN_IGNORED" })
		require.Equal(t, want, cfg.AutoVocabularyMinIgnored, value)
	}
}

func TestLoad_RejectSuppressionOverrides(t *testing.T) {
	env := map[string]string{
		"GF_REJECT_SUPPRESSION":             "true",
		"GF_REJECT_SUPPRESSION_TTL_SECONDS": "60",
	}
	cfg := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.True(t, cfg.RejectSuppressionEnabled)
	require.Equal(t, 60*time.Second, cfg.RejectSuppressionTTL,
		"GF_REJECT_SUPPRESSION_TTL_SECONDS=60 must parse to 60s, not 60ns")
}

// Phase-E dialect spelling guard: the deterministic US->GB revert
// (correction.NewDialectSpellingRepair over the embedded VarCon lexicon)
// is OFF by default. Enable is an eval-gated operator action after the
// Phase-E gates pass (full cold golden + clean-text FP at or below
// baseline). The British-only-by-default semantics live in the wiring
// (main.go): the flag is ignored on non-British deploys, so American
// deploys never pay the construction cost — see main.go for the
// conditional that gates both the LLM rebuild and the 316KB embed parse.
// Config discipline is exception-free: every new GF_* gate defaults to
// the legacy behaviour so existing deploys are byte-identical until the
// operator opts in.
func TestLoad_DialectSpellingGuardDefaultsFalse(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.False(t, cfg.DialectSpellingGuard,
		"GF_DIALECT_SPELLING_GUARD must default false")
}

// Phase-B TrustedCategories: env-driven calibration gate. The field is
// loaded as raw CSV (default "") and parsed into a validated []string on the
// way into the EscalationPolicy literal in main.go — see ParseTrustedCategories
// tests below. Default empty preserves the legacy behaviour
// (SkipLLMForSpellingOnly off, TrustedCategories empty).
func TestLoad_EscalationTrustedCategoriesDefaultsEmpty(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, "", cfg.EscalationTrustedCategories,
		"GF_ESCALATION_TRUSTED_CATEGORIES must default \"\" so legacy deploys stay byte-identical")
}

func TestLoad_EscalationTrustedCategoriesOverride(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_ESCALATION_TRUSTED_CATEGORIES" {
			return "spelling,typography", true
		}
		return "", false
	})
	require.Equal(t, "spelling,typography", cfg.EscalationTrustedCategories,
		"parser must surface the raw CSV; main.go runs ParseTrustedCategories on it")
}

// ParseTrustedCategories validates GF_ESCALATION_TRUSTED_CATEGORIES against
// the trustable category set (correction.IsTrustableCategory). A typo or an
// attempt to trust grammar MUST error — the caller (main.go) ignores the
// whole variable and falls back to the legacy empty set, never honoring
// an incomplete/typo'd subset: the operator typed "spelling,typo" expecting
// spelling, the parser silently accepts spelling, and the deploy's
// behaviour diverges from intent in a hard-to-diagnose way.
func TestParseTrustedCategories(t *testing.T) {
	t.Run("empty string returns empty list no error", func(t *testing.T) {
		got, err := ParseTrustedCategories("")
		require.NoError(t, err)
		require.Empty(t, got)
	})
	t.Run("valid list trims and lowercases", func(t *testing.T) {
		got, err := ParseTrustedCategories("  Spelling , TYPOGRAPHY,punctuation")
		require.NoError(t, err)
		require.ElementsMatch(t, []string{"spelling", "typography", "punctuation"}, got)
	})
	t.Run("single token", func(t *testing.T) {
		got, err := ParseTrustedCategories("spelling")
		require.NoError(t, err)
		require.Equal(t, []string{"spelling"}, got)
	})
	t.Run("unknown token rejected", func(t *testing.T) {
		_, err := ParseTrustedCategories("spelling,bogus")
		require.Error(t, err)
	})
	t.Run("literal grammar rejected", func(t *testing.T) {
		got, err := ParseTrustedCategories("spelling,grammar")
		require.Error(t, err)
		require.Empty(t, got)
		require.Contains(t, err.Error(), "grammar",
			"error must name the rejected token so the operator can diagnose")
	})
	t.Run("empty token (consecutive commas) rejected", func(t *testing.T) {
		got, err := ParseTrustedCategories("spelling,,typography")
		require.Error(t, err)
		require.Empty(t, got)
	})
	t.Run("trailing comma rejected", func(t *testing.T) {
		_, err := ParseTrustedCategories("spelling,")
		require.Error(t, err)
	})
	t.Run("only whitespace inside token rejected", func(t *testing.T) {
		_, err := ParseTrustedCategories("spelling, ,typography")
		require.Error(t, err)
	})
	t.Run("whole variable rejected on any bad token", func(t *testing.T) {
		// A typo'd subset must NOT silently parse into the remaining tokens.
		// That's the whole reason the parser exists — partial success on a
		// typo is a foot-gun.
		got, err := ParseTrustedCategories("spelling,bogus,typography")
		require.Error(t, err)
		require.Empty(t, got)
	})
	t.Run("all four trustable categories accepted together", func(t *testing.T) {
		got, err := ParseTrustedCategories("spelling,punctuation,typography,style")
		require.NoError(t, err)
		require.ElementsMatch(t, []string{"spelling", "punctuation", "typography", "style"}, got)
	})
}

func TestLoad_DialectSpellingGuardOverrides(t *testing.T) {
	t.Run("true", func(t *testing.T) {
		cfg := Load(func(k string) (string, bool) {
			if k == "GF_DIALECT_SPELLING_GUARD" {
				return "true", true
			}
			return "", false
		})
		require.True(t, cfg.DialectSpellingGuard,
			"GF_DIALECT_SPELLING_GUARD=true must enable the guard")
	})
	t.Run("false", func(t *testing.T) {
		cfg := Load(func(k string) (string, bool) {
			if k == "GF_DIALECT_SPELLING_GUARD" {
				return "false", true
			}
			return "", false
		})
		require.False(t, cfg.DialectSpellingGuard,
			"GF_DIALECT_SPELLING_GUARD=false must explicitly disable, not fall through to the default")
	})
	t.Run("1", func(t *testing.T) {
		cfg := Load(func(k string) (string, bool) {
			if k == "GF_DIALECT_SPELLING_GUARD" {
				return "1", true
			}
			return "", false
		})
		require.True(t, cfg.DialectSpellingGuard,
			"GF_DIALECT_SPELLING_GUARD=1 must parse as true (getBool convention)")
	})
}

// Display calibration is off by default so it does not change response confidence.
// If the operator enables it, the default TTL is 300 seconds and the minimum is 10 samples.
func TestLoad_ConfidenceCalibrationDefaults(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.False(t, cfg.ConfidenceCalibration,
		"GF_CONFIDENCE_CALIBRATION must default false")
	require.Equal(t, 300, cfg.CalibrationTTLSeconds,
		"GF_CALIBRATION_TTL_SECONDS must default 300")
	require.Equal(t, 10, cfg.CalibrationMinSamples,
		"GF_CALIBRATION_MIN_SAMPLES must default 10")
}

func TestLoad_ConfidenceCalibrationOverrides(t *testing.T) {
	env := map[string]string{
		"GF_CONFIDENCE_CALIBRATION":  "true",
		"GF_CALIBRATION_TTL_SECONDS": "60",
		"GF_CALIBRATION_MIN_SAMPLES": "25",
	}
	cfg := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.True(t, cfg.ConfidenceCalibration)
	require.Equal(t, 60, cfg.CalibrationTTLSeconds)
	require.Equal(t, 25, cfg.CalibrationMinSamples)
}

// Escalation calibration is off by default so it does not change routing without an explicit setting.
func TestLoad_EscalationCalibratedDefaultsFalse(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.False(t, cfg.EscalationCalibrated,
		"GF_ESCALATION_CALIBRATED must default false")
}

func TestLoad_EscalationCalibratedOverride(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_ESCALATION_CALIBRATED" {
			return "true", true
		}
		return "", false
	})
	require.True(t, cfg.EscalationCalibrated)
}

// GECToR runs one time by default. The range of one to three limits work for each request.
func TestLoad_GECToRPassesDefaultsOne(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, 1, cfg.GECToRPasses,
		"GF_GECTOR_PASSES must default to 1 (today's single-pass, byte-identical behaviour)")
}

func TestLoad_GECToRPassesValidValue(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_GECTOR_PASSES" {
			return "2", true
		}
		return "", false
	})
	require.Equal(t, 2, cfg.GECToRPasses)
}

func TestLoad_GECToRPassesClampsBelowOne(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_GECTOR_PASSES" {
			return "0", true
		}
		return "", false
	})
	require.Equal(t, 1, cfg.GECToRPasses, "GF_GECTOR_PASSES=0 must clamp up to 1")
}

func TestLoad_GECToRPassesClampsAboveThree(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_GECTOR_PASSES" {
			return "4", true
		}
		return "", false
	})
	require.Equal(t, 3, cfg.GECToRPasses, "GF_GECTOR_PASSES=4 must clamp down to 3")
}

func TestLoad_GECToRSplitContractionsDefaultsOn(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.True(t, cfg.GECToRSplitContractions)
}

func TestClampGECToRPasses(t *testing.T) {
	require.Equal(t, 1, clampGECToRPasses(0))
	require.Equal(t, 1, clampGECToRPasses(1))
	require.Equal(t, 2, clampGECToRPasses(2))
	require.Equal(t, 3, clampGECToRPasses(3))
	require.Equal(t, 3, clampGECToRPasses(4))
	require.Equal(t, 1, clampGECToRPasses(-5))
}

// One candidate keeps N-best off. Sequential mode works with backends without an `n` parameter.
func TestLoad_NBestDefaults(t *testing.T) {
	cfg := Load(func(string) (string, bool) { return "", false })
	require.Equal(t, 1, cfg.LLMNBest, "GF_LLM_NBEST must default to 1 (off)")
	require.InDelta(t, 0.3, cfg.LLMNBestTemperature, 1e-9)
	require.Equal(t, "sequential", cfg.LLMNBestWire, "sequential is the portable BYO-safe default")
}

func TestLoad_NBestOverrides(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		switch k {
		case "GF_LLM_NBEST":
			return "3", true
		case "GF_LLM_NBEST_TEMPERATURE":
			return "0.7", true
		case "GF_LLM_NBEST_WIRE":
			return "n_param", true
		}
		return "", false
	})
	require.Equal(t, 3, cfg.LLMNBest)
	require.InDelta(t, 0.7, cfg.LLMNBestTemperature, 1e-9)
	require.Equal(t, "n_param", cfg.LLMNBestWire)
}

func TestLoad_NBestWireInvalidValueFallsBackToSequential(t *testing.T) {
	cfg := Load(func(k string) (string, bool) {
		if k == "GF_LLM_NBEST_WIRE" {
			return "bogus", true
		}
		return "", false
	})
	require.Equal(t, "sequential", cfg.LLMNBestWire,
		"an invalid GF_LLM_NBEST_WIRE must fall back to the portable default, not silently no-op the whole feature")
}

func TestValidateNBestWire(t *testing.T) {
	require.Equal(t, "sequential", validateNBestWire("sequential"))
	require.Equal(t, "n_param", validateNBestWire("n_param"))
	require.Equal(t, "sequential", validateNBestWire(""))
	require.Equal(t, "sequential", validateNBestWire("bogus"))
}

// Not parallel: the test replaces the default logger.
func TestLoadWarnsAboutUnreadableSettings(t *testing.T) {
	for _, tc := range []struct {
		name, setting, value string
		used                 string // empty: the setting is readable, no warning
		got                  func(Config) any
		want                 any
	}{
		{"number", "GF_GECTOR_MIN_CONFIDENCE", "high", "0", func(c Config) any { return c.GECToRMinConfidence }, 0.0},
		{"decimal comma", "GF_ESCALATE_MIN_CONFIDENCE", "0,8", "0.7", func(c Config) any { return c.EscalateMinConfidence }, 0.7},
		{"readable number", "GF_GECTOR_MIN_CONFIDENCE", "0.7", "", func(c Config) any { return c.GECToRMinConfidence }, 0.7},
		{"empty number", "GF_GECTOR_MIN_CONFIDENCE", "", "", func(c Config) any { return c.GECToRMinConfidence }, 0.0},
		{"whole number", "GF_RETENTION_DAYS", "30d", "90", func(c Config) any { return c.RetentionDays }, 90},
		{"fraction", "GF_RETENTION_DAYS", "1.5", "90", func(c Config) any { return c.RetentionDays }, 90},
		{"readable whole number", "GF_RETENTION_DAYS", "30", "", func(c Config) any { return c.RetentionDays }, 30},
		{"empty whole number", "GF_RETENTION_DAYS", "", "", func(c Config) any { return c.RetentionDays }, 90},
		{"duration", "GF_PERSONALIZATION_TTL", "300", "5m0s", func(c Config) any { return c.PersonalizationTTL }, 5 * time.Minute},
		{"readable duration", "GF_PERSONALIZATION_TTL", "10m", "", func(c Config) any { return c.PersonalizationTTL }, 10 * time.Minute},
		{"empty duration", "GF_PERSONALIZATION_TTL", "", "", func(c Config) any { return c.PersonalizationTTL }, 5 * time.Minute},
		{"boolean, default true", "GF_HARPER_ENABLED", "True", "false", func(c Config) any { return c.HarperEnabled }, false},
		{"low memory", "GF_GECTOR_LOW_MEMORY", "true", "", func(c Config) any { return c.GECToRLowMemory }, true},
		{"split contractions", "GF_GECTOR_SPLIT_CONTRACTIONS", "false", "", func(c Config) any { return c.GECToRSplitContractions }, false},
		{"boolean, default false", "GF_FASTPATH_CHAT_FILTERS", "yes", "false", func(c Config) any { return c.FastPathChatFilters }, false},
		{"true", "GF_FASTPATH_CHAT_FILTERS", "true", "", func(c Config) any { return c.FastPathChatFilters }, true},
		{"TRUE", "GF_FASTPATH_CHAT_FILTERS", "TRUE", "", func(c Config) any { return c.FastPathChatFilters }, true},
		{"1", "GF_FASTPATH_CHAT_FILTERS", "1", "", func(c Config) any { return c.FastPathChatFilters }, true},
		{"false", "GF_HARPER_ENABLED", "false", "", func(c Config) any { return c.HarperEnabled }, false},
		{"FALSE", "GF_HARPER_ENABLED", "FALSE", "", func(c Config) any { return c.HarperEnabled }, false},
		{"0", "GF_HARPER_ENABLED", "0", "", func(c Config) any { return c.HarperEnabled }, false},
		{"empty boolean", "GF_HARPER_ENABLED", "", "", func(c Config) any { return c.HarperEnabled }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })

			cfg := Load(func(key string) (string, bool) { return tc.value, key == tc.setting })

			require.Equal(t, tc.want, tc.got(cfg))
			if tc.used == "" {
				require.Empty(t, logs.String())
				return
			}
			var line struct{ Level, Msg, Setting, Requested, Used string }
			require.NoError(t, json.Unmarshal(logs.Bytes(), &line), "want one log line, got %q", logs.String())
			require.Equal(t, "WARN", line.Level)
			require.Contains(t, line.Msg, "cannot read setting")
			require.Equal(t, tc.setting, line.Setting)
			require.Equal(t, tc.value, line.Requested)
			require.Equal(t, tc.used, line.Used)
		})
	}
}

func TestLoadDefaultsGiveNoWarning(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	Load(func(string) (string, bool) { return "", false })

	require.Empty(t, logs.String())
}

func TestLoad_FastPathChatSkipCapitals(t *testing.T) {
	for value, want := range map[string]bool{"": false, "false": false, "true": true} {
		cfg := Load(func(k string) (string, bool) { return value, k == "GF_FASTPATH_CHAT_SKIP_CAPITALS" && value != "" })
		require.Equal(t, want, cfg.FastPathChatSkipCapitals, "value %q", value)
	}
}
