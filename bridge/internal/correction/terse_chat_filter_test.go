package correction

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFastPathTerseChatFilter(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, original, replacement string
		rule                              string
		model                             Model
		drop                              bool
	}{
		{"article", "grab notebook", "notebook", "a notebook", "GECTOR_APPEND", ModelGECToR, true},
		{"article suffix", "grab notebook", "grab", "grab the", "GECTOR_APPEND", ModelGECToR, true},
		{"article after a contraction", "haven’t clue", "haven’t", "haven’t a", "GECTOR_APPEND", ModelGECToR, true},
		{"article insertion", "grab notebook", "", "an ", "GECTOR_APPEND", ModelGECToR, true},
		{"function word", "going home", "going", "going to", "GECTOR_APPEND", ModelGECToR, true},
		{"punctuation", "fine, see you", ",", ".", "GECTOR_REPLACE", ModelGECToR, true},
		{"punctuation widened", "fine, see you", "fine,", "fine.", "GECTOR_REPLACE", ModelGECToR, true},
		{"punctuated request", "grab notebook!", "notebook", "a notebook", "GECTOR_APPEND", ModelGECToR, false},
		{"Harper", "grab notebook", "notebook", "a notebook", "GECTOR_APPEND", ModelHarper, false},
		{"other rule", "grab notebook", "notebook", "a notebook", "GECTOR_REPLACE", ModelGECToR, false},
		{"content word", "grab notebook", "notebook", "blue notebook", "GECTOR_APPEND", ModelGECToR, false},
		{"multiple words", "grab notebook", "notebook", "the blue notebook", "GECTOR_APPEND", ModelGECToR, false},
		{"same word prefix", "grab notebook", "notebook", "notebooka", "GECTOR_APPEND", ModelGECToR, false},
		{"multiple changes", "fine, see you", ", see", ". See", "GECTOR_REPLACE", ModelGECToR, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := strings.Index(tc.text, tc.original)
			require.GreaterOrEqual(t, start, 0)
			suggestion := Suggestion{
				Span: Span{start, start + len(tc.original)}, Replacement: tc.replacement,
				Model: tc.model, RuleID: tc.rule, Confidence: .95,
			}
			for _, enabled := range []bool{false, true} {
				svc := NewService(fakePB{}, []Corrector{fakeCorrector{name: string(tc.model), sugs: []Suggestion{suggestion}}}, nil, &fakeStore{}, "m", fastPolicy())
				svc.SetFastPathTerseChatFilter(enabled)
				want := 1
				if enabled && tc.drop {
					want = 0
				}
				var previews []Correction
				got, err := svc.CorrectStaged(context.Background(), Request{Text: tc.text}, func(preview Correction) {
					previews = append(previews, preview)
				})
				require.NoError(t, err)
				require.NotEmpty(t, previews)
				require.Len(t, previews[len(previews)-1].Suggestions, want, "preview (filter enabled: %t)", enabled)
				require.Len(t, got.Suggestions, want, "final response (filter enabled: %t)", enabled)
				if want != 0 {
					require.Equal(t, tc.replacement, got.Suggestions[0].Replacement)
				}
			}
		})
	}
}

func TestFastPathTerseChatFilterBeforeOverlapResolution(t *testing.T) {
	t.Parallel()
	span := Span{Start: 5, End: 13}
	harper := Suggestion{Span: span, Model: ModelHarper, Replacement: "notebooks", Confidence: .8}
	gector := Suggestion{Span: span, Model: ModelGECToR, RuleID: "GECTOR_APPEND", Replacement: "a notebook", Confidence: .95}
	svc := NewService(fakePB{}, []Corrector{
		fakeCorrector{name: string(ModelHarper), sugs: []Suggestion{harper}},
		fakeCorrector{name: string(ModelGECToR), sugs: []Suggestion{gector}},
	}, nil, &fakeStore{}, "m", fastPolicy())
	svc.SetFastPathChatFilters(true)
	svc.SetFastPathTerseChatFilter(true)
	var previews []Correction
	result, err := svc.CorrectStaged(context.Background(), Request{Text: "grab notebook"}, func(preview Correction) {
		previews = append(previews, preview)
	})
	require.NoError(t, err)
	require.Len(t, previews, 2)
	for _, correction := range append(previews, result) {
		require.Len(t, correction.Suggestions, 1)
		require.Equal(t, ModelHarper, correction.Suggestions[0].Model)
	}
}

type terseChatArticleCorrector struct{}

func (terseChatArticleCorrector) Name() Model { return ModelGECToR }

func (terseChatArticleCorrector) Correct(_ context.Context, request Request) ([]Suggestion, error) {
	if start := strings.Index(request.Text, "notebook"); start >= 0 {
		return []Suggestion{{
			Span: Span{Start: start, End: start + len("notebook")}, Model: ModelGECToR,
			RuleID: "GECTOR_APPEND", Replacement: "a notebook", Confidence: .95,
		}}, nil
	}
	return nil, nil
}

func TestFastPathTerseChatFilterUsesWholeRequestWithCache(t *testing.T) {
	t.Parallel()
	svc := NewService(fakePB{}, []Corrector{terseChatArticleCorrector{}}, nil, &fakeStore{}, "m", fastPolicy())
	svc.SetFastPathTerseChatFilter(true)
	svc.SetSentenceCache(8)
	for _, tc := range []struct {
		text string
		want int
	}{
		{"Grab notebook.\nWait!", 1},
		{"Grab notebook.\nWait", 0},
		{"Grab notebook.\nWait!", 1},
	} {
		require.Len(t, SegmentSentences(tc.text), 2)
		result, err := svc.CorrectStaged(context.Background(), Request{Text: tc.text}, func(preview Correction) {
			require.Len(t, preview.Suggestions, tc.want)
		})
		require.NoError(t, err)
		require.Len(t, result.Suggestions, tc.want)
	}
	hits, _ := svc.sentenceCache.stats()
	require.Positive(t, hits)
}

func TestTerseChatFilterKeepsBeWithALimitOfItsOwn(t *testing.T) {
	t.Parallel()
	const text = "make sure they not late"
	insertion := func(word, replacement string) Suggestion {
		start := strings.Index(text, word)
		return Suggestion{
			Span: Span{start, start + len(word)}, Replacement: replacement,
			Model: ModelGECToR, RuleID: "GECTOR_APPEND", Confidence: .95,
		}
	}
	be, article := insertion("they", "they are"), insertion("sure", "sure that")
	own, other := GECToRChatLimits{GECToRBe: .85}, GECToRChatLimits{GECToRForm: .85}
	for _, tc := range []struct {
		name   string
		source Source
		limits GECToRChatLimits
		want   []string
	}{
		{"limit for be", SourceOpenCode, own, []string{"they are"}},
		{"different limit", SourceOpenCode, other, []string{}},
		{"browser", SourceBrowser, own, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(fakePB{}, []Corrector{
				fakeCorrector{name: string(ModelGECToR), sugs: []Suggestion{article, be}},
			}, nil, &fakeStore{}, "m", fastPolicy())
			svc.SetFastPathTerseChatFilter(true)
			svc.SetGECToRChatMinConfidence(tc.limits)
			var previews []Correction
			final, err := svc.CorrectStaged(context.Background(), Request{Text: text, Source: tc.source}, func(preview Correction) {
				previews = append(previews, preview)
			})
			require.NoError(t, err)
			require.Equal(t, tc.want, replacementsOf(previews[len(previews)-1]), "preview")
			require.Equal(t, tc.want, replacementsOf(final), "final response")
		})
	}
}
