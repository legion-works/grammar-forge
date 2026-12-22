package correction

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

// spellingNoiseCorrector flags each occurrence of a word, so that spans follow the sentence that the pipeline sends.
type spellingNoiseCorrector struct {
	word        string
	rule        string
	model       Model
	noCandidate bool
}

func (c spellingNoiseCorrector) Name() Model { return c.model }

func (c spellingNoiseCorrector) Correct(_ context.Context, request Request) ([]Suggestion, error) {
	start := strings.Index(request.Text, c.word)
	if start < 0 {
		return nil, nil
	}
	suggestion := Suggestion{
		Span: Span{Start: start, End: start + len(c.word)}, NoCandidate: c.noCandidate,
		Model: c.model, RuleID: c.rule, Category: CategorySpelling, Confidence: .95,
	}
	if !c.noCandidate {
		suggestion.Replacement = "fixed"
	}
	return []Suggestion{suggestion}, nil
}

func (spellingNoiseCorrector) HasLongerWord(prefix string) bool {
	word := strings.ToLower(prefix)
	for _, known := range []string{"tomorrow", "élan", "florpish"} {
		if len(word) < len(known) && strings.HasPrefix(known, word) {
			return true
		}
	}
	return false
}

func newSpellingNoiseService(word string) (*Service, *fakeStore) {
	st := &fakeStore{}
	corrector := spellingNoiseCorrector{word: word, rule: "SpellCheck", model: ModelHarper}
	return NewService(fakePB{}, []Corrector{corrector}, nil, st, "m", fastPolicy()), st
}

// requireStagedSuggestions checks the last preview and the final response.
func requireStagedSuggestions(t *testing.T, svc *Service, request Request, want int) {
	t.Helper()
	var previews []Correction
	final, err := svc.CorrectStaged(t.Context(), request, func(preview Correction) {
		previews = append(previews, preview)
	})
	require.NoError(t, err)
	require.NotEmpty(t, previews)
	preview := previews[len(previews)-1]
	require.Len(t, preview.Suggestions, want, "preview of %q", request.Text)
	require.Len(t, final.Suggestions, want, "final response for %q", request.Text)
	require.Equal(t, final.Score, preview.Score)
}

func TestFastPathSkipUnfinishedWord(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, word string
		drop             bool
	}{
		{"unfinished", "I will see you tomorr", "tomorr", true},
		{"only word", "tomorr", "tomorr", true},
		{"upper case", "SEE YOU TOMORR", "TOMORR", true},
		{"title case", "Tomorr", "Tomorr", true},
		{"multi-byte text before", "Café — naïve 👋 tomorr", "tomorr", true},
		{"multi-byte word", "with él", "él", true},
		{"typo that is not a prefix", "I will see you tomorow", "tomorow", false},
		{"complete word only", "I will see you tomorrow", "tomorrow", false},
		{"space after", "I will see you tomorr ", "tomorr", false},
		{"newline after", "I will see you tomorr\n", "tomorr", false},
		{"full stop after", "I will see you tomorr.", "tomorr", false},
		{"not the last word", "tomorr is fine", "tomorr", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, enabled := range []bool{false, true} {
				svc, _ := newSpellingNoiseService(tc.word)
				svc.SetFastPathSkipUnfinishedWord(enabled)
				want := 1
				if enabled && tc.drop {
					want = 0
				}
				requireStagedSuggestions(t, svc, Request{Text: tc.text}, want)
			}
		})
	}
}

func TestFastPathSkipNonProseSpelling(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, word string
		drop             bool
	}{
		{"digit", "use wrod2 here", "wrod2", true},
		{"underscore", "use wrod_wrod here", "wrod_wrod", true},
		{"camel case", "use wrodWrod here", "wrodWrod", true},
		{"multi-byte camel case", "use éÀb here", "éÀb", true},
		{"slash before", "see /wrod here", "wrod", true},
		{"backslash before", `see \wrod here`, "wrod", true},
		{"at sign before", "see @wrod here", "wrod", true},
		{"number sign before", "see #wrod here", "wrod", true},
		{"equals sign before", "see a=wrod here", "wrod", true},
		{"tilde before", "see ~wrod here", "wrod", true},
		{"dollar sign before", "see $wrod here", "wrod", true},
		{"underscore before", "see _wrod here", "wrod", true},
		{"short flag", "run -wrod here", "wrod", true},
		{"long flag", "run --wrod here", "wrod", true},
		{"flag at start", "--wrod here", "wrod", true},
		{"flag after newline", "run\n-wrod here", "wrod", true},
		{"full stop joins", "see foo.wrod here", "wrod", true},
		{"missing space after full stop", "This is the end.Nxet one", "Nxet", true},
		{"colon joins", "see name:wrod here", "wrod", true},
		{"multi-byte before colon", "see é:wrod here", "wrod", true},
		{"dotfile", "see .wrod here", "wrod", true},
		{"dotfile at start", ".wrod here", "wrod", true},
		{"slash after", "see wrod/ here", "wrod", true},
		{"backslash after", `see wrod\ here`, "wrod", true},
		{"underscore after", "see wrod_ here", "wrod", true},
		{"equals sign after", "see wrod= here", "wrod", true},
		{"parenthesis after", "see wrod() here", "wrod", true},
		{"parenthesis and argument after", "see wrod(x) here", "wrod", true},
		{"parenthesis and longer argument after", "see wrod(size) here", "wrod", true},
		{"bracket after", "see wrod[0] here", "wrod", true},
		{"at sign after", "see wrod@host here", "wrod", true},
		{"full stop and letter after", "see wrod.com here", "wrod", true},
		{"full stop and multi-byte letter after", "see wrod.é here", "wrod", true},
		{"colon and digit after", "see wrod:80 here", "wrod", true},

		{"plain", "see wrod here", "wrod", false},
		{"multi-byte text before", "Café — naïve 👋 wrod here", "wrod", false},
		{"upper case", "see WROD here", "WROD", false},
		{"title case", "see Wrod here", "Wrod", false},
		{"hyphen between words", "please re-chek it", "chek", false},
		{"hyphen after", "a chekc-in desk", "chekc", false},
		{"double hyphen between words", "this--wrod here", "wrod", false},
		{"three hyphens", "see ---wrod here", "wrod", false},
		{"list item", "- wrod here", "wrod", false},
		{"full stop ends sentence", "see wrod. Then go", "wrod", false},
		{"full stop at end", "see wrod.", "wrod", false},
		{"colon and space after", "see wrod: here", "wrod", false},
		{"colon after space", "see :wrod here", "wrod", false},
		{"colon at start", ":wrod here", "wrod", false},
		{"parenthesis before", "see (wrod) here", "wrod", false},
		{"spaced parenthesis after", "see wrod (here)", "wrod", false},
		{"optional plural", "send the wrod(s) by Friday", "wrod", false},
		{"optional plural with es", "Please send the wrod(es) by Friday.", "wrod", false},
		{"optional plural in upper case", "SEND THE WROD(ES)", "WROD", false},
		{"quotation marks", `see "wrod" here`, "wrod", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, enabled := range []bool{false, true} {
				svc, _ := newSpellingNoiseService(tc.word)
				svc.SetFastPathSkipNonProseSpelling(enabled)
				want := 1
				if enabled && tc.drop {
					want = 0
				}
				requireStagedSuggestions(t, svc, Request{Text: tc.text}, want)
			}
		})
	}
}

func TestSpellingNoiseRulesAreIndependent(t *testing.T) {
	t.Parallel()
	svc, _ := newSpellingNoiseService("tomorr")
	svc.SetFastPathSkipNonProseSpelling(true)
	requireStagedSuggestions(t, svc, Request{Text: "see you tomorr"}, 1)

	svc, _ = newSpellingNoiseService("wrod")
	svc.SetFastPathSkipUnfinishedWord(true)
	requireStagedSuggestions(t, svc, Request{Text: "see /wrod here"}, 1)
}

func TestSpellingNoiseFiltersApplyToAdvisories(t *testing.T) {
	t.Parallel()
	corrector := spellingNoiseCorrector{word: "tomorr", rule: "SpellCheck", model: ModelHarper, noCandidate: true}
	st := &fakeStore{}
	svc := NewService(fakePB{}, []Corrector{corrector}, nil, st, "m", fastPolicy())
	requireStagedSuggestions(t, svc, Request{Text: "see you tomorr", Advisory: true}, 1)
	require.EqualValues(t, 1, st.count)

	svc.SetFastPathSkipUnfinishedWord(true)
	requireStagedSuggestions(t, svc, Request{Text: "see you tomorr", Advisory: true}, 0)
	require.EqualValues(t, 1, st.count, "a hidden suggestion must not be logged")
	requireStagedSuggestions(t, svc, Request{Text: "see /tomorr here", Advisory: true}, 1)

	svc.SetFastPathSkipNonProseSpelling(true)
	requireStagedSuggestions(t, svc, Request{Text: "see /tomorr here", Advisory: true}, 0)
}

func TestSpellingNoiseFiltersKeepOtherRules(t *testing.T) {
	t.Parallel()
	for _, corrector := range []spellingNoiseCorrector{
		{word: "tomorr", rule: "OtherRule", model: ModelHarper},
		{word: "tomorr", rule: "GECTOR_REPLACE", model: ModelGECToR},
	} {
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
		svc.SetFastPathSkipUnfinishedWord(true)
		svc.SetFastPathSkipNonProseSpelling(true)
		requireStagedSuggestions(t, svc, Request{Text: "see you tomorr"}, 1)
		requireStagedSuggestions(t, svc, Request{Text: "see you /tomorr"}, 1)
	}
}

func TestSkipUnfinishedWordDecisionIsNotCachedWithSentence(t *testing.T) {
	t.Parallel()
	for _, chat := range []bool{false, true} {
		svc, _ := newSpellingNoiseService("tomorr")
		svc.SetFastPathChatFilters(chat)
		svc.SetSentenceCache(8)
		svc.SetFastPathSkipUnfinishedWord(true)
		for _, tc := range []struct {
			text string
			want int
		}{
			{"All is well.\nSee you tomorr", 0},
			{"All is well.\nSee you tomorr\nThanks.", 1},
			{"All is well.\nSee you tomorr", 0},
			{"All is well.\nSee you tomorr\n", 1},
		} {
			require.GreaterOrEqual(t, len(SegmentSentences(tc.text)), 2)
			requireStagedSuggestions(t, svc, Request{Text: tc.text}, tc.want)
		}
		hits, _ := svc.sentenceCache.stats()
		require.GreaterOrEqual(t, hits, uint64(4), "the last sentence must come from the cache")
	}
}

// reloadingCorrector gives a different dictionary answer for each call, as a reload can do.
type reloadingCorrector struct {
	spellingNoiseCorrector
	calls *atomic.Int64
}

func (c reloadingCorrector) HasLongerWord(string) bool { return c.calls.Add(1)%2 == 0 }

func TestSpellingNoiseUsesOneDecisionForScoreAndEdits(t *testing.T) {
	t.Parallel()
	const text = "see you tomorr"
	for _, firstCall := range []int64{0, 1} {
		calls := &atomic.Int64{}
		calls.Store(firstCall)
		corrector := reloadingCorrector{spellingNoiseCorrector{word: "tomorr", rule: "SpellCheck", model: ModelHarper}, calls}
		st := &fakeStore{}
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, st, "m", fastPolicy())
		svc.SetFastPathSkipUnfinishedWord(true)
		var results []Correction
		final, err := svc.CorrectStaged(t.Context(), Request{Text: text}, func(preview Correction) {
			results = append(results, preview)
		})
		require.NoError(t, err)
		for _, result := range append(results, final) {
			require.Equal(t, score(text, result.Suggestions), result.Score, "first call %d", firstCall)
		}
		require.EqualValues(t, len(final.Suggestions), st.count)
		if len(final.Suggestions) > 0 {
			require.Equal(t, applyAll(text, final.Suggestions), st.lastEvent.Suggestion)
		}
	}
}
