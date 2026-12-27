package correction

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGECToREditKind(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, original, replacement, ruleID string
		want                                GECToREditKind
	}{
		{"comma after a word", "However", "However,", "GECTOR_APPEND", GECToRPunctuation},
		{"apostrophe", "dont", "don't", "GECTOR_REPLACE", GECToRPunctuation},
		{"space", "every day", "everyday", "GECTOR_REPLACE", GECToRPunctuation},
		{"deleted comma", ",", "", "GECTOR_DELETE", GECToRPunctuation},
		{"other script", "привет", "привет,", "GECTOR_APPEND", GECToRPunctuation},
		{"case rule", "london", "London", "GECTOR_TRANSFORM_CASE_CAPITAL", GECToRCase},
		{"case rule with other letters", "dont", "Do", "GECTOR_TRANSFORM_CASE_CAPITAL", GECToRCase},
		{"case without a case rule", "london", "London", "GECTOR_REPLACE", GECToRCase},
		{"case and apostrophe", "dont", "Don't", "GECTOR_REPLACE", GECToRCase},
		{"added word", "go", "go to", "GECTOR_APPEND", GECToRAppend},
		{"deleted word", " the", "", "GECTOR_DELETE", GECToRDelete},
		{"empty replacement", "the", "", "GECTOR_REPLACE", GECToRDelete},
		{"verb form", "go", "goes", "GECTOR_TRANSFORM_VERB_VB_VBZ", GECToRForm},
		{"number", "book", "books", "GECTOR_TRANSFORM_AGREEMENT_PLURAL", GECToRForm},
		{"other word", "chess", "cheese", "GECTOR_REPLACE", GECToRReplace},
		{"digit", "2", "3", "GECTOR_REPLACE", GECToRReplace},
		{"unknown rule", "a", "an", "", GECToRReplace},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, gectorEditKind(tc.original, Suggestion{Replacement: tc.replacement, RuleID: tc.ruleID}))
		})
	}
}

func TestGECToRChatMinConfidence(t *testing.T) {
	t.Parallel()
	const text = "However he go to london with chese."
	edit := func(original, replacement, ruleID string, confidence float64) Suggestion {
		start := strings.Index(text, original)
		return Suggestion{
			Span: Span{Start: start, End: start + len(original)}, Replacement: replacement,
			Model: ModelGECToR, RuleID: ruleID, Confidence: confidence,
		}
	}
	comma := edit("However", "However,", "GECTOR_APPEND", 1)
	form := edit("go", "goes", "GECTOR_TRANSFORM_VERB_VB_VBZ", .94)
	capital := edit("london", "London", "GECTOR_TRANSFORM_CASE_CAPITAL", .9)
	word := edit("chese", "chess", "GECTOR_REPLACE", .8)
	harper := word
	harper.Model, harper.RuleID, harper.Replacement, harper.Confidence = ModelHarper, "SpellCheck", "cheese", .5

	all := []string{"However,", "goes", "London", "chess"}
	limits := GECToRChatLimits{GECToRReplace: .95, GECToRForm: .95, GECToRCase: .9, GECToRPunctuation: GECToRKindOff}
	for _, tc := range []struct {
		name    string
		source  Source
		minimum float64
		limits  GECToRChatLimits
		want    []string
	}{
		{"off", SourceOpenCode, 0, nil, all},
		{"opencode", SourceOpenCode, 0, limits, []string{"London", "cheese"}},
		{"vencord", SourceVencord, 0, limits, []string{"London", "cheese"}},
		{"browser", SourceBrowser, 0, limits, all},
		{"LanguageTool", SourceLanguageTool, 0, limits, all},
		{"no source", "", 0, limits, all},
		{"equal to the limit stays", SourceOpenCode, 0, GECToRChatLimits{GECToRForm: .94, GECToRReplace: .8}, all},
		{"limit of one is not off", SourceOpenCode, 0, GECToRChatLimits{GECToRPunctuation: 1}, all},
		{"kind without a limit", SourceOpenCode, 0, GECToRChatLimits{GECToRForm: .95}, []string{"However,", "London", "chess"}},
		{"general minimum is higher", SourceOpenCode, .92, GECToRChatLimits{GECToRCase: .5}, []string{"However,", "goes", "cheese"}},
		{"general minimum in the browser", SourceBrowser, .92, limits, []string{"However,", "goes", "cheese"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(fakePB{}, []Corrector{
				fakeCorrector{name: string(ModelHarper), sugs: []Suggestion{harper}},
				fakeCorrector{name: string(ModelGECToR), sugs: []Suggestion{comma, form, capital, word}},
			}, nil, &fakeStore{}, "m", fastPolicy())
			svc.SetGECToRMinConfidence(tc.minimum)
			svc.SetGECToRChatMinConfidence(tc.limits)
			var previews []Correction
			final, err := svc.CorrectStaged(context.Background(), Request{Text: text, Source: tc.source}, func(preview Correction) {
				previews = append(previews, preview)
			})
			require.NoError(t, err)
			require.Len(t, previews, 2)
			require.Equal(t, tc.want, replacementsOf(previews[1]), "preview")
			require.Equal(t, tc.want, replacementsOf(final), "final response")
		})
	}
	require.True(t, math.IsInf(GECToRKindOff, 1))
}

// GECToR can change a comma into a full stop and give the next word a capital letter.
// One of these edits without the other makes the sentence incorrect.
func TestGECToRChatMinConfidenceKeepsSentenceBoundariesTogether(t *testing.T) {
	t.Parallel()
	live := GECToRChatLimits{GECToRReplace: .95, GECToRForm: .95, GECToRCase: .9, GECToRPunctuation: GECToRKindOff}
	capitals := GECToRChatLimits{GECToRCase: .9}
	for _, tc := range []struct {
		name, text string
		edits      sentenceEditCorrector
		source     Source
		limits     GECToRChatLimits
		want       []string
	}{
		{
			"hidden full stop", "The disk is full, see the logs.",
			sentenceEditCorrector{{",", ".", .96}, {"see", "See", .92}},
			SourceOpenCode, live,
			[]string{},
		},
		{
			"full stop after a word", "The disk is full see the logs.",
			sentenceEditCorrector{{"full", "full.", .96}, {"see", "See", .92}},
			SourceVencord, live,
			[]string{},
		},
		{
			"hidden capital letter", "The disk is full, see the logs.",
			sentenceEditCorrector{{",", ".", .96}, {"see", "See", .88}},
			SourceOpenCode, capitals,
			[]string{},
		},
		{
			"both edits stay", "The disk is full, see the logs.",
			sentenceEditCorrector{{",", ".", .96}, {"see", "See", .92}},
			SourceOpenCode, capitals,
			[]string{".", "See"},
		},
		{
			"browser", "The disk is full, see the logs.",
			sentenceEditCorrector{{",", ".", .96}, {"see", "See", .92}},
			SourceBrowser, live,
			[]string{".", "See"},
		},
		{
			"capital letter later in the text", "The disk is full, in london too.",
			sentenceEditCorrector{{",", ".", .96}, {"london", "London", .92}},
			SourceOpenCode, live,
			[]string{"London"},
		},
		{
			"edit without a capital letter", "The disk is full, sea the logs.",
			sentenceEditCorrector{{",", ".", .96}, {"sea", "see", .96}},
			SourceOpenCode, live,
			[]string{"see"},
		},
		{
			"hidden comma before a name", "In june london is warm.",
			sentenceEditCorrector{{"june", "june,", .96}, {"london", "London", .92}},
			SourceOpenCode, live,
			[]string{"London"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(fakePB{}, []Corrector{tc.edits}, nil, &fakeStore{}, "m", fastPolicy())
			svc.SetGECToRChatMinConfidence(tc.limits)
			got, err := svc.Correct(t.Context(), Request{Text: tc.text, Source: tc.source})
			require.NoError(t, err)
			require.Equal(t, tc.want, replacementsOf(got))
		})
	}
}

// A sentence from the browser must not give its answer to a chat message.
func TestGECToRChatMinConfidenceKeepsCachedSourcesApart(t *testing.T) {
	t.Parallel()
	const text = "He go home. She is here."
	svc := NewService(fakePB{}, []Corrector{
		sentenceEditCorrector{{"go", "goes", .8}},
	}, nil, &fakeStore{}, "m", fastPolicy())
	svc.SetSentenceCache(8)
	svc.SetGECToRChatMinConfidence(GECToRChatLimits{GECToRReplace: .95})
	for _, step := range []struct {
		source Source
		want   []string
	}{
		{SourceBrowser, []string{"goes"}},
		{SourceOpenCode, []string{}},
		{SourceBrowser, []string{"goes"}},
		{SourceVencord, []string{}},
	} {
		got, err := svc.Correct(t.Context(), Request{Text: text, Source: step.source})
		require.NoError(t, err)
		require.Equal(t, step.want, replacementsOf(got), step.source)
	}
	hits, _ := svc.sentenceCache.stats()
	require.EqualValues(t, 4, hits, "the same kind of source must use the cache")
}
