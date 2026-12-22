package correction

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGECToRMinConfidence(t *testing.T) {
	t.Parallel()
	const text = "I like chese."
	span := Span{Start: 7, End: 12}
	harper := Suggestion{Span: span, Model: ModelHarper, Replacement: "cheese", Confidence: .5}
	gector := Suggestion{Span: span, Model: ModelGECToR, RuleID: "GECTOR_REPLACE", Replacement: "chess", Confidence: .65}
	other := Suggestion{Span: Span{Start: 2, End: 6}, Model: ModelGECToR, RuleID: "GECTOR_REPLACE", Replacement: "liked", Confidence: .7}
	for _, tc := range []struct {
		name    string
		minimum float64
		want    []string
	}{
		{"off", 0, []string{"liked", "chess"}},
		{"hidden edit does not block Harper", .7, []string{"liked", "cheese"}},
		{"Harper has no minimum", 1, []string{"cheese"}},
		{"negative", -.1, []string{"liked", "chess"}},
		{"above one", 1.1, []string{"liked", "chess"}},
		{"not a number", math.NaN(), []string{"liked", "chess"}},
	} {
		for _, chatFilters := range []bool{false, true} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				source := []Suggestion{other, gector}
				svc := NewService(fakePB{}, []Corrector{
					fakeCorrector{name: string(ModelHarper), sugs: []Suggestion{harper}},
					fakeCorrector{name: string(ModelGECToR), sugs: source},
				}, nil, &fakeStore{}, "m", fastPolicy())
				svc.SetFastPathChatFilters(chatFilters)
				svc.SetGECToRMinConfidence(tc.minimum)
				var previews []Correction
				final, err := svc.CorrectStaged(context.Background(), Request{Text: text}, func(preview Correction) {
					previews = append(previews, preview)
				})
				require.NoError(t, err)
				require.Len(t, previews, 2)
				require.Equal(t, tc.want, replacementsOf(previews[1]), "preview")
				require.Equal(t, tc.want, replacementsOf(final), "final response")
				require.Equal(t, []Suggestion{other, gector}, source)
			})
		}
	}
}

func replacementsOf(correction Correction) []string {
	out := make([]string, 0, len(correction.Suggestions))
	for _, suggestion := range correction.Suggestions {
		out = append(out, suggestion.Replacement)
	}
	return out
}
