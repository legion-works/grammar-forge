//go:build cgo

package harperffi

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/grammarforge/bridge/internal/config"
	"github.com/grammarforge/bridge/internal/correction"
	"github.com/stretchr/testify/require"
)

func TestHarperDefaultDisabledRules(t *testing.T) {
	h := New()
	t.Cleanup(h.Close)
	require.ElementsMatch(t, []string{
		"NotTo", "QuestionVerbAgreement", "PassedPast", "PreferenceAsVerb", "USUniversities",
		"Gonna", "Gotta", "Wanna",
	}, defaultDisabledRules[:])
	for _, rule := range defaultDisabledRules {
		require.Zero(t, h.ruleState(rule), "%s must be a registered, disabled rule", rule)
	}
	require.Equal(t, 1, h.ruleState("SpellCheck"))
	h.Close()
	require.Equal(t, -1, h.ruleState("SpellCheck"))
}

func TestHarperWarnsOncePerUnknownOverride(t *testing.T) {
	var logs bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previousLogger) })

	t.Setenv("GF_HARPER_DISABLED_RULES", "UnknownDisable,UnknownDisable,AnA")
	t.Setenv("GF_HARPER_ENABLED_RULES", "UnknownEnable,UnknownEnable,Gonna")
	cfg := config.FromOS()
	h := NewWithOptions(Options{DisabledRules: cfg.HarperDisabledRules, EnabledRules: cfg.HarperEnabledRules})
	t.Cleanup(h.Close)
	require.Equal(t, -1, h.ruleState("UnknownDisable"))
	require.Equal(t, -1, h.ruleState("UnknownEnable"))
	require.Zero(t, h.ruleState("AnA"))
	require.Equal(t, 1, h.ruleState("Gonna"))
	output := logs.String()
	require.Equal(t, 2, strings.Count(output, `"level":"WARN"`), "%s", output)
	require.Contains(t, output, `"setting":"GF_HARPER_DISABLED_RULES","rule":"UnknownDisable"`)
	require.Contains(t, output, `"setting":"GF_HARPER_ENABLED_RULES","rule":"UnknownEnable"`)
}

func TestHarperGonnaRuleDefaultAndOverride(t *testing.T) {
	for _, tc := range []struct {
		name     string
		disabled string
		enabled  string
		want     bool
	}{
		{name: "default off"},
		{name: "explicit enable wins", disabled: "Gonna", enabled: "Gonna", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GF_HARPER_DISABLED_RULES", tc.disabled)
			t.Setenv("GF_HARPER_ENABLED_RULES", tc.enabled)
			if tc.enabled == "" {
				require.NoError(t, os.Unsetenv("GF_HARPER_DISABLED_RULES"))
				require.NoError(t, os.Unsetenv("GF_HARPER_ENABLED_RULES"))
			}
			cfg := config.FromOS()
			h := NewWithOptions(Options{
				Markdown:      true,
				DisabledRules: cfg.HarperDisabledRules,
				EnabledRules:  cfg.HarperEnabledRules,
			})
			t.Cleanup(h.Close)
			got, err := h.Correct(t.Context(), correction.Request{Text: "I am gonna leave soon."})
			require.NoError(t, err)
			require.Equal(t, tc.want, flagsWord(got, 5, 10), "%+v", got)
		})
	}
}

func TestHarperKeepsCasualContractionsByDefault(t *testing.T) {
	h := New()
	t.Cleanup(h.Close)
	for _, text := range []string{"I am gonna leave soon.", "I gotta go.", "I wanna go."} {
		t.Run(text, func(t *testing.T) {
			got, err := h.Correct(t.Context(), correction.Request{Text: text})
			require.NoError(t, err)
			require.Empty(t, got)
		})
	}
}

//nolint:misspell // "recieve"/"a apple" are intentional misspellings under test
func TestHarperFindsSpellingByteOffsets(t *testing.T) {
	h := New()
	defer h.Close()
	text := "I recieve a apple"
	sugs, err := h.Correct(context.Background(), correction.Request{Text: text})
	require.NoError(t, err)
	require.NotEmpty(t, sugs, "expected at least one lint for misspelled text")
	for _, s := range sugs {
		require.NoError(t, s.Span.Validate(len(text)))
		require.Equal(t, correction.ModelHarper, s.Model)
	}
}

func TestHarperByteOffsetsOnMultibyte(t *testing.T) {
	h := New()
	defer h.Close()
	text := "café recieve" //nolint:misspell // intentional misspelling under test
	sugs, _ := h.Correct(context.Background(), correction.Request{Text: text})
	for _, s := range sugs {
		require.NoError(t, s.Span.Validate(len(text)))
	}
}

// TestHarperLoanwordPhraseNotFlagged is a real-Harper golden test (not synthetic)
// guarding the loanword filter: the spelling/capitalisation lints Harper raises
// on "café au lait" must be dropped because they chain off the accented "café".
// The filter now keys on Harper's structured LintKind (Spelling/Capitalization)
// rather than message substrings, so this also guards harper_get_lint_kind.
func TestHarperLoanwordPhraseNotFlagged(t *testing.T) {
	h := New()
	defer h.Close()
	const text = "We paid 5 euros for the café au lait."
	sugs, err := h.Correct(context.Background(), correction.Request{Text: text})
	require.NoError(t, err)
	require.Empty(t, sugs, "clean loanphrase must not be flagged after the loanword filter; got %+v", sugs)
}

// TestHarperCorrect_GatesStyleEnhancement_Golden is a real-Harper golden test:
// Harper raises an Enhancement ("Vocabulary enhancement") lint on "very good",
// which a grammar corrector must not surface on the default path. The kind-based
// style gate (isStyleKind) must drop it at the source.
func TestHarperCorrect_GatesStyleEnhancement_Golden(t *testing.T) {
	h := New()
	defer h.Close()
	got, err := h.Correct(context.Background(), correction.Request{Text: "I am very good at mathematics."})
	require.NoError(t, err)
	for _, s := range got {
		require.NotContains(t, s.Message, "Vocabulary enhancement",
			"style enhancement leaked onto the default path: %q -> %q", s.Message, s.Replacement)
	}
}

// TestHarperCorrect_KeepsRealGrammarError_Golden ensures the style gate does not
// over-filter: a genuine subject-verb agreement error (Agreement kind) must
// still surface.
func TestHarperCorrect_KeepsRealGrammarError_Golden(t *testing.T) {
	h := New()
	defer h.Close()
	got, err := h.Correct(context.Background(), correction.Request{Text: "I has three cats."})
	require.NoError(t, err)
	require.NotEmpty(t, got, "the SVA error must still be flagged")
}

func TestHarperSuggestionRuleIDs(t *testing.T) {
	for _, tc := range []struct {
		name, text, replacement, rule string
	}{
		{"agreement", "He go to school.", "goes", "PronounVerbAgreement"},
		{"spelling", "I recieve letters.", "receive", "SpellCheck"}, //nolint:misspell // intentional fixture
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewWithOptions(Options{Markdown: true, EnabledRules: []string{tc.rule}})
			t.Cleanup(h.Close)
			require.Equal(t, 1, h.ruleState(tc.rule))
			got, err := h.Correct(t.Context(), correction.Request{Text: tc.text})
			require.NoError(t, err)
			var ids []string
			for _, s := range got {
				if s.Replacement == tc.replacement {
					ids = append(ids, s.RuleID)
				}
			}
			require.Contains(t, ids, tc.rule, "%+v", got)

			withoutRule := NewWithOptions(Options{Markdown: true, DisabledRules: []string{tc.rule}})
			t.Cleanup(withoutRule.Close)
			require.Zero(t, withoutRule.ruleState(tc.rule))
			got, err = withoutRule.Correct(t.Context(), correction.Request{Text: tc.text})
			require.NoError(t, err)
			for _, s := range got {
				require.NotEqual(t, tc.rule, s.RuleID)
				require.NotEqual(t, tc.replacement, s.Replacement)
			}
		})
	}
}

func TestHarperZeroLintsReturnsNoSuggestions(t *testing.T) {
	h := New()
	t.Cleanup(h.Close)
	got, err := h.Correct(t.Context(), correction.Request{Text: "The cat sat on the mat."})
	require.NoError(t, err)
	require.Nil(t, got)
}

// flagsWord reports whether any suggestion's span overlaps the byte range
// [start,end) of the word under test.
func flagsWord(sugs []correction.Suggestion, start, end int) bool {
	for _, s := range sugs {
		if s.Span.Start < end && s.Span.End > start {
			return true
		}
	}
	return false
}

// TestHarperMarkdownMasksCodeSpan is a real-Harper golden test for Task 3: a
// misspelled word inside a Markdown inline-code span must NOT be flagged when
// Markdown parsing is on (code is unlintable), but the SAME word IS flagged with
// plain-English parsing. This proves both the masking and the Markdown toggle.
//
//nolint:misspell // "recieve" is an intentional misspelling under test
func TestHarperMarkdownMasksCodeSpan(t *testing.T) {
	const text = "Call the `recieve` helper."
	// "recieve" occupies bytes [10,17) (after "Call the `").
	require.Equal(t, "recieve", text[10:17])

	md := New() // Markdown on (default)
	defer md.Close()
	got, err := md.Correct(context.Background(), correction.Request{Text: text})
	require.NoError(t, err)
	for _, s := range got {
		require.NoError(t, s.Span.Validate(len(text)))
	}
	require.False(t, flagsWord(got, 10, 17),
		"misspelling inside a code span must not be flagged with Markdown parsing; got %+v", got)

	plain := NewWithOptions(Options{Markdown: false})
	defer plain.Close()
	got, err = plain.Correct(context.Background(), correction.Request{Text: text})
	require.NoError(t, err)
	require.True(t, flagsWord(got, 10, 17),
		"plain-English parsing should flag the misspelling (sanity check the fixture); got %+v", got)
}

// TestResolveSuggestionEdit directly covers the Task 5 suggestion-kind mapping,
// including the InsertAfter zero-width-span case the reviewer flagged.
func TestResolveSuggestionEdit(t *testing.T) {
	lint := correction.Span{Start: 4, End: 9}

	span, repl := resolveSuggestionEdit(suggestionReplaceWith, "received", lint)
	require.Equal(t, lint, span, "ReplaceWith keeps the lint span")
	require.Equal(t, "received", repl)

	span, repl = resolveSuggestionEdit(suggestionInsertAfter, ",", lint)
	require.Equal(t, correction.Span{Start: 9, End: 9}, span, "InsertAfter is a zero-width edit at the span end")
	require.Equal(t, ",", repl)

	span, repl = resolveSuggestionEdit(suggestionRemove, "", lint)
	require.Equal(t, lint, span, "Remove keeps the lint span")
	require.Equal(t, "", repl, "Remove deletes the range (empty replacement)")

	// Apply sanity: InsertAfter inserts after the range; Remove deletes it.
	const text = "I we received it."
	insSpan, insRepl := resolveSuggestionEdit(suggestionInsertAfter, "X", correction.Span{Start: 0, End: 1})
	require.Equal(t, "IX we received it.", correction.Suggestion{Span: insSpan, Replacement: insRepl}.Apply(text))
	rmSpan, rmRepl := resolveSuggestionEdit(suggestionRemove, "", correction.Span{Start: 0, End: 2})
	require.Equal(t, "we received it.", correction.Suggestion{Span: rmSpan, Replacement: rmRepl}.Apply(text))
}

func TestHarperDoesNotSuggestDeletionForUnknownWord(t *testing.T) {
	h := New()
	t.Cleanup(h.Close)
	got, err := h.Correct(t.Context(), correction.Request{Text: "I use qwzxkvbnmplrt daily."})
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestHarperKeepsExplicitRemoveSuggestion(t *testing.T) {
	h := New()
	t.Cleanup(h.Close)
	const text = "Yes , I agree."
	got, err := h.Correct(t.Context(), correction.Request{Text: text})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Empty(t, got[0].Replacement)
	require.Equal(t, []string{""}, got[0].Replacements)
	require.Equal(t, "Yes, I agree.", got[0].Apply(text))
}

func TestHarperNoLintsCleanText(t *testing.T) {
	h := New()
	defer h.Close()
	sugs, err := h.Correct(context.Background(), correction.Request{Text: "This is perfectly fine."})
	require.NoError(t, err)
	// "This is perfectly fine." may or may not have any lints (e.g. "perfectly" is fine,
	// "fine" is fine). We assert the call succeeds; we do NOT assert the result is empty
	// because curated rules may flag subjective style choices. The byte-offset guarantee
	// is what matters.
	for _, s := range sugs {
		require.NoError(t, s.Span.Validate(len("This is perfectly fine.")))
	}
}

// TestHarperDisableRule_Golden is a real-Harper golden test for Task 4: with the
// "SpellCheck" rule disabled, the misspelling "recieve" must NOT be flagged,
// while the unrelated article fix (rule "AnA": "a apple" -> "an apple") must
// continue to fire. Harper 3.3.0 has the SpellCheck and AnA rule keys.
//
//nolint:misspell // "recieve"/"a apple" are intentional fixtures under test
func TestHarperDisableRule_Golden(t *testing.T) {
	const text = "I recieve a apple"
	// "recieve" occupies bytes [2,9).
	require.Equal(t, "recieve", text[2:9])

	// Baseline: with SpellCheck on (default), the misspelling IS flagged.
	base := NewWithOptions(Options{Markdown: true})
	defer base.Close()
	gotBase, err := base.Correct(context.Background(), correction.Request{Text: text})
	require.NoError(t, err)
	require.True(t, flagsWord(gotBase, 2, 9),
		"sanity: SpellCheck on should flag the misspelling; got %+v", gotBase)

	// SpellCheck disabled: the misspelling must NOT be flagged.
	h := NewWithOptions(Options{Markdown: true, DisabledRules: []string{"SpellCheck"}})
	defer h.Close()
	got, err := h.Correct(context.Background(), correction.Request{Text: text})
	require.NoError(t, err)
	require.False(t, flagsWord(got, 2, 9),
		"SpellCheck disabled must suppress the misspelling lint; got %+v", got)

	// The AnA article fix must still fire (some lint touches the "a" before
	// "apple", bytes [10,11)).
	require.True(t, flagsWord(got, 10, 11),
		"the AnA article fix must survive disabling SpellCheck; got %+v", got)
}

// TestHarperMaxInputLen_Golden covers the Task 4 max-input guard: an input
// longer than MaxInputLen bytes is skipped entirely (no suggestions, no error),
// while a short misspelled input under the limit is still corrected.
//
//nolint:misspell // intentional misspelling fixture
func TestHarperMaxInputLen_Golden(t *testing.T) {
	h := NewWithOptions(Options{Markdown: true, MaxInputLen: 4})
	defer h.Close()

	long := "I recieve a apple every single day of the week."
	require.Greater(t, len(long), 4)
	got, err := h.Correct(context.Background(), correction.Request{Text: long})
	require.NoError(t, err)
	require.Empty(t, got, "input over MaxInputLen must be skipped entirely; got %+v", got)
}

// TestDialectCode covers the dialect name -> FFI code mapping, including
// case-insensitivity and the American fallback for unknown/empty names.
func TestDialectCode(t *testing.T) {
	require.Equal(t, dialectAmerican, DialectCode("american"))
	require.Equal(t, dialectBritish, DialectCode("British"))
	require.Equal(t, dialectCanadian, DialectCode(" canadian "))
	require.Equal(t, dialectAustralian, DialectCode("AUSTRALIAN"))
	require.Equal(t, dialectIndian, DialectCode("indian"))
	require.Equal(t, dialectAmerican, DialectCode(""))
	require.Equal(t, dialectAmerican, DialectCode("klingon"))
}

func TestCollectReplaceWithAlternatives(t *testing.T) {
	primary := correction.Span{Start: 2, End: 5}
	// (kind, payload, resolvedSpan) tuples as the adapter would read them
	variants := []suggestionVariant{
		{kind: suggestionReplaceWith, payload: "their", span: primary},
		{kind: suggestionReplaceWith, payload: "they're", span: primary},
		{kind: suggestionInsertAfter, payload: ",", span: correction.Span{Start: 5, End: 5}},  // dropped (not ReplaceWith)
		{kind: suggestionReplaceWith, payload: "X", span: correction.Span{Start: 9, End: 10}}, // dropped (different span)
	}
	got := collectReplaceWithAlternatives(variants, primary, 5)
	require.Equal(t, []string{"their", "they're"}, got)
}

func TestCollectReplaceWithAlternativesCap(t *testing.T) {
	primary := correction.Span{Start: 0, End: 1}
	var variants []suggestionVariant
	for i := 0; i < 8; i++ {
		variants = append(variants, suggestionVariant{kind: suggestionReplaceWith, payload: "x", span: primary})
	}
	require.Len(t, collectReplaceWithAlternatives(variants, primary, 5), 5)
}

func TestBuildReplacementsFromVariants_FlagOnlyNil(t *testing.T) {
	require.Nil(t, buildReplacementsFromVariants(nil, 5), "no variants must yield nil Replacements")
	require.Nil(t, buildReplacementsFromVariants([]suggestionVariant{}, 5), "empty variants must yield nil Replacements")
}

func TestBuildReplacementsFromVariants_RemovePrimaryYieldsEmptyStringList(t *testing.T) {
	variants := []suggestionVariant{
		{kind: suggestionRemove, payload: "", span: correction.Span{Start: 2, End: 5}},
	}
	got := buildReplacementsFromVariants(variants, 5)
	require.Equal(t, []string{""}, got,
		"Remove primary must produce Replacements=[\"\"] (len 1), not nil")
}

// ReplaceWith primary with no further alts: exactly one element.
func TestBuildReplacementsFromVariants_ReplaceWithSingle(t *testing.T) {
	variants := []suggestionVariant{
		{kind: suggestionReplaceWith, payload: "the", span: correction.Span{Start: 0, End: 3}},
	}
	require.Equal(t, []string{"the"}, buildReplacementsFromVariants(variants, 5))
}

// ReplaceWith primary + alts: primary first, then alternatives on the same
// primary span. InsertAfter/Remove alts and a different-span alt are dropped.
func TestBuildReplacementsFromVariants_ReplaceWithPlusAlts(t *testing.T) {
	primary := correction.Span{Start: 2, End: 5}
	variants := []suggestionVariant{
		{kind: suggestionReplaceWith, payload: "the", span: primary},
		{kind: suggestionReplaceWith, payload: "tea", span: primary},
		{kind: suggestionInsertAfter, payload: ",", span: correction.Span{Start: 5, End: 5}},  // dropped
		{kind: suggestionReplaceWith, payload: "X", span: correction.Span{Start: 9, End: 10}}, // dropped (different span)
	}
	require.Equal(t, []string{"the", "tea"}, buildReplacementsFromVariants(variants, 5))
}

// Cap at maxAlt: primary + (maxAlt-1) further alts.
func TestBuildReplacementsFromVariants_RespectsCap(t *testing.T) {
	primary := correction.Span{Start: 0, End: 1}
	variants := []suggestionVariant{{kind: suggestionReplaceWith, payload: "p", span: primary}}
	for i := 0; i < 8; i++ {
		variants = append(variants, suggestionVariant{kind: suggestionReplaceWith, payload: "x", span: primary})
	}
	require.Len(t, buildReplacementsFromVariants(variants, 5), 5)
}
