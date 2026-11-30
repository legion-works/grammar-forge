package correction

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFilterAmbiguousHarperSpelling(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		word       string
		candidates []string
		primary    string
		gectorSpan *Span
		abstain    bool
	}{
		{name: "tied multi-edit replacements", word: "zzzz", candidates: []string{"tree", "book"}, abstain: true},
		{name: "non-ASCII candidate", word: "ZZZZ", candidates: []string{"TRÉE", "BOOK"}},
		{name: "case-folded tie", word: "ZZZZ", candidates: []string{"zzab", "ZZcd"}, abstain: true},
		{name: "one close alternative", word: "zzzz", candidates: []string{"tree", "book", "zzza"}},
		{name: "transposition", word: "wrod", candidates: []string{"tree", "bag", "word"}},
		{name: "insert one letter", word: "wrd", candidates: []string{"bag", "sun", "word"}},
		{name: "delete one letter", word: "woord", candidates: []string{"bag", "sun", "word"}},
		{name: "untied first two", word: "zzzz", candidates: []string{"zinc", "book"}},
		{name: "single distinct candidate", word: "zzzz", candidates: []string{"tree", "tree"}},
		{name: "single candidate", word: "zzzz", candidates: []string{"tree"}},
		{name: "more than five candidates", word: "zzzz", candidates: []string{"tree", "book", "leaf", "sand", "road", "rock"}},
		{name: "primary differs from first candidate", word: "zzzz", candidates: []string{"tree", "book"}, primary: "book"},
		{name: "possible insertion conflict", word: "zzzz", candidates: []string{"tree", "book"}, gectorSpan: &Span{4, 4}},
		{name: "exact GECToR edit", word: "zzzz", candidates: []string{"tree", "book"}, gectorSpan: &Span{0, 4}},
		{name: "unrelated GECToR edit", word: "zzzz", candidates: []string{"tree", "book"}, gectorSpan: &Span{5, 10}, abstain: true},
		{name: "non-ASCII input", word: "ézzz", candidates: []string{"tree", "book"}},
		{name: "phrase replacement", word: "zzzz", candidates: []string{"tree", "book", "the end"}},
		{name: "long word", word: strings.Repeat("z", 33), candidates: []string{"tree", "book"}},
		{name: "long candidate", word: "zzzz", candidates: []string{"tree", "book", strings.Repeat("a", 33)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spelling := Suggestion{
				Span: Span{0, len(tc.word)}, Replacement: tc.candidates[0], Replacements: tc.candidates,
				Model: ModelHarper, Category: CategorySpelling,
			}
			if tc.primary != "" {
				spelling.Replacement = tc.primary
			}
			grammar := spelling
			grammar.Category = CategoryGrammar
			other := []Suggestion{grammar}
			if tc.gectorSpan != nil {
				other = append(other, Suggestion{Span: *tc.gectorSpan, Replacement: "b", Model: ModelGECToR})
			}
			input := append([]Suggestion{spelling}, other...)
			want := input
			if tc.abstain {
				want = other
			}
			require.Equal(t, want, filterAmbiguousHarperSpelling(tc.word+" words", input))
			require.Equal(t, append([]Suggestion{spelling}, other...), input)
		})
	}
}

func TestSpellingEditDistanceCountsSingleEdits(t *testing.T) {
	t.Parallel()
	for _, pair := range [][2]string{{"wrod", "word"}, {"wrd", "word"}, {"woord", "word"}, {"ward", "word"}} {
		require.Equal(t, 1, spellingEditDistance(pair[0], pair[1]), pair)
	}
	require.Zero(t, spellingEditDistance("WoRd", "word"))
}

func TestServiceFastPathSpellingFilterRequiresCompletedGECToR(t *testing.T) {
	t.Parallel()
	request := Request{Text: "zzzz words."}
	spelling := Suggestion{
		Span: Span{0, 4}, Replacement: "tree", Replacements: []string{"tree", "book"},
		Model: ModelHarper, Category: CategorySpelling, Confidence: .95,
	}
	for _, tc := range []struct {
		name        string
		enabled     bool
		gector      Corrector
		abstain     bool
		chatFilters bool
	}{
		{name: "default", gector: fakeCorrector{name: string(ModelGECToR)}},
		{name: "GECToR leaves word unchanged", enabled: true, gector: fakeCorrector{name: string(ModelGECToR)}, abstain: true, chatFilters: true},
		{name: "GECToR not configured", enabled: true},
		{name: "GECToR fails", enabled: true, gector: fakeCorrector{name: string(ModelGECToR), err: errAlways}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			correctors := []Corrector{fakeCorrector{name: string(ModelHarper), sugs: []Suggestion{spelling}}}
			if tc.gector != nil {
				correctors = append(correctors, tc.gector)
			}
			service := NewService(fakePB{}, correctors, nil, &fakeStore{}, "m", fastPolicy())
			if tc.enabled {
				service.SetFastPathSpellingFilter(true)
			}
			service.SetFastPathChatFilters(tc.chatFilters)
			var frames []Correction
			final, err := service.CorrectStaged(context.Background(), request, func(preview Correction) {
				frames = append(frames, preview)
			})
			require.NoError(t, err)
			require.Len(t, frames, len(correctors))
			require.Equal(t, []Suggestion{spelling}, frames[0].Suggestions)
			if tc.abstain {
				require.Empty(t, frames[1].Suggestions)
				require.Empty(t, final.Suggestions)
			} else {
				require.Equal(t, []Suggestion{spelling}, frames[len(frames)-1].Suggestions)
				require.Len(t, final.Suggestions, 1)
				require.Equal(t, spelling.Replacements, final.Suggestions[0].Replacements)
			}
		})
	}
}
