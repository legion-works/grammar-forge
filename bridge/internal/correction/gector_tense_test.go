package correction

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// GECToR cannot know the tense that the writer of a short message means.
func TestChatLimitsHideChangesOfTense(t *testing.T) {
	t.Parallel()
	const text = "ask them and have it send, he go now, the two cup stay"
	edit := func(original, replacement, ruleID string) Suggestion {
		start := strings.Index(text, original)
		return Suggestion{
			Span: Span{Start: start, End: start + len(original)}, Replacement: replacement,
			Model: ModelGECToR, RuleID: ruleID, Confidence: .95,
		}
	}
	edits := []Suggestion{
		edit("ask", "asked", "GECTOR_TRANSFORM_VERB_VB_VBD"),
		edit("send", "sent", "GECTOR_TRANSFORM_VERB_VB_VBN"),
		edit("go", "goes", "GECTOR_TRANSFORM_VERB_VB_VBZ"),
		edit("cup", "cups", "GECTOR_TRANSFORM_AGREEMENT_PLURAL"),
	}
	limits := GECToRChatLimits{GECToRForm: .85, "tense": GECToRKindOff}
	all, agreement := []string{"asked", "sent", "goes", "cups"}, []string{"goes", "cups"}
	for _, tc := range []struct {
		name   string
		source Source
		limits GECToRChatLimits
		want   []string
	}{
		{"opencode", SourceOpenCode, limits, agreement},
		{"vencord", SourceVencord, limits, agreement},
		{"no limit for the tense", SourceOpenCode, GECToRChatLimits{GECToRForm: .85}, all},
		{"browser", SourceBrowser, limits, all},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(fakePB{}, []Corrector{fakeCorrector{name: string(ModelGECToR), sugs: edits}},
				nil, &fakeStore{}, "m", fastPolicy())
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
