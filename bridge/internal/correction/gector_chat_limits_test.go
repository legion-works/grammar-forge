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

func TestGECToREditPart(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		original, replacement, ruleID string
		want                          GECToREditKind
	}{
		{"they", "they are", "GECTOR_APPEND", GECToRBe},
		{"You", "You are", "GECTOR_APPEND", GECToRBe},
		{"I", "I am", "GECTOR_APPEND", GECToRBe},
		{"It", "It is", "GECTOR_APPEND", GECToRBe},
		{"they", "they is", "GECTOR_APPEND", ""},
		{"it", "it are", "GECTOR_APPEND", ""},
		{"There", "There is", "GECTOR_APPEND", ""},
		{"they", "they were", "GECTOR_APPEND", ""},
		{"runs", "runs out", "GECTOR_APPEND", ""},
		{"is", "are", "GECTOR_REPLACE", GECToRAgreement},
		{"are", "is", "GECTOR_REPLACE", GECToRAgreement},
		{"A", "An", "GECTOR_REPLACE", GECToRAgreement},
		{"is", "was", "GECTOR_REPLACE", ""},
		{"windoow", "window", "GECTOR_REPLACE", GECToRTypo},
		{"gradne", "garden", "GECTOR_REPLACE", GECToRTypo},
		{"umbrrelly", "umbrella", "GECTOR_REPLACE", GECToRTypo},
		{"out", "our", "GECTOR_REPLACE", GECToRTypo},
		{"on", "in", "GECTOR_REPLACE", ""},
		{"at", "on", "GECTOR_REPLACE", ""},
		{"round", "around", "GECTOR_REPLACE", ""},
		{"towards", "toward", "GECTOR_REPLACE", ""},
		{"cause", "because", "GECTOR_REPLACE", ""},
		{"banked", "bank", "GECTOR_REPLACE", ""},
		{"issue", "question", "GECTOR_REPLACE", ""},
		{"u", "I", "GECTOR_REPLACE", ""},
		{"go", "goes", "GECTOR_TRANSFORM_VERB_VB_VBZ", ""},
		{"goes", "go", "GECTOR_TRANSFORM_VERB_VBZ_VB", ""},
		{"book", "books", "GECTOR_TRANSFORM_AGREEMENT_PLURAL", ""},
		{"book", "Book", "GECTOR_TRANSFORM_CASE_CAPITAL", ""},
		{"send", "sent", "GECTOR_TRANSFORM_VERB_VB_VBN", GECToRTense},
		{"take", "took", "GECTOR_TRANSFORM_VERB_VB_VBD", GECToRTense},
		{"working", "work", "GECTOR_TRANSFORM_VERB_VBG_VB", GECToRTense},
		{"sees", "seen", "GECTOR_TRANSFORM_VERB_VBZ_VBN", GECToRTense},
	} {
		t.Run(tc.original+" "+tc.replacement, func(t *testing.T) {
			t.Parallel()
			kind := gectorEditKind(tc.original, Suggestion{Replacement: tc.replacement, RuleID: tc.ruleID})
			require.Equal(t, tc.want, gectorEditPart(kind, tc.original, Suggestion{Replacement: tc.replacement, RuleID: tc.ruleID}))
		})
	}
}

func TestGECToRChatLimitOfAPart(t *testing.T) {
	t.Parallel()
	typo := Suggestion{Replacement: "window", RuleID: "GECTOR_REPLACE"}
	word := Suggestion{Replacement: "question", RuleID: "GECTOR_REPLACE"}
	be := Suggestion{Replacement: "they are", RuleID: "GECTOR_APPEND"}
	limits := GECToRChatLimits{GECToRReplace: GECToRKindOff, GECToRTypo: .9}
	require.InDelta(t, .9, limits.minimum("windoow", typo), 0)
	require.True(t, math.IsInf(limits.minimum("issue", word), 1))
	require.InDelta(t, .95, GECToRChatLimits{GECToRReplace: .95}.minimum("windoow", typo), 0, "no limit for the part")
	require.Zero(t, limits.minimum("they", be), "no limit for the kind")
	// A part can have a lower limit than its kind, also zero.
	require.Zero(t, GECToRChatLimits{GECToRReplace: .95, GECToRTypo: 0}.minimum("windoow", typo))
	form := Suggestion{Replacement: "goes", RuleID: "GECTOR_TRANSFORM_VERB_VB_VBZ"}
	tense := Suggestion{Replacement: "gone", RuleID: "GECTOR_TRANSFORM_VERB_VB_VBN"}
	forms := GECToRChatLimits{GECToRForm: .85, GECToRTense: GECToRKindOff}
	require.InDelta(t, .85, forms.minimum("go", form), 0)
	require.True(t, math.IsInf(forms.minimum("go", tense), 1))
	require.InDelta(t, .85, GECToRChatLimits{GECToRForm: .85}.minimum("go", tense), 0, "without a limit of its own")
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
