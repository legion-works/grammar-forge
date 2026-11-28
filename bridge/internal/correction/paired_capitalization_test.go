package correction

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServicePairedCapitalizationRules(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, boundary, want string
		confidence                 float64
		model                      Model
		paired                     bool
	}{
		{"comma to period", "We left, they stayed.", ".", "We left. They stayed.", .85, ModelGECToR, true},
		{"no boundary", "We left, they stayed.", "", "We left, they stayed.", .99, ModelGECToR, false},
		{"semicolon is not a sentence end", "We left, they stayed.", ";", "We left; they stayed.", .99, ModelGECToR, false},
		{"below threshold", "We left, they stayed.", ".", "We left. they stayed.", .849, ModelGECToR, false},
		{"Harper repair unchanged", "We left, they stayed.", ".", "We left. they stayed.", .99, ModelHarper, false},
		{"original sentence start unchanged", "We left. they stayed.", "", "We left. They stayed.", .1, ModelGECToR, false},
		{"multibyte prefix", "Café closed, they stayed.", ".", "Café closed. They stayed.", .99, ModelGECToR, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := tc.text
			svc := newPairedCapitalizationTestService(tc.boundary, tc.model, tc.confidence)
			svc.SetFastPathPairedCapitalization(true, .85)
			var preview Correction
			got, err := svc.CorrectStaged(t.Context(), Request{Text: text}, func(frame Correction) { preview = frame })
			require.NoError(t, err)
			require.Equal(t, tc.want, applyAll(text, got.Suggestions))
			if tc.model == ModelGECToR {
				require.Equal(t, tc.want, applyAll(text, preview.Suggestions))
			}
			if tc.paired {
				require.Len(t, got.Suggestions, 1)
				joint := got.Suggestions[0]
				require.NoError(t, joint.Span.ValidateText(text))
				require.Equal(t, ", they", text[joint.Span.Start:joint.Span.End])
				require.Equal(t, ". They", joint.Replacement)
				require.Equal(t, []string{". They"}, joint.Replacements)
				require.Equal(t, ModelHarper, joint.Model)
				require.Equal(t, CategoryPunctuation, joint.Category)
				require.Equal(t, .8, joint.Confidence)
			}
		})
	}
}

func newPairedCapitalizationTestService(boundary string, capModel Model, confidence float64) *Service {
	svc := NewService(fakePB{}, []Corrector{
		pairedCapitalizationTestCorrector{model: ModelHarper, target: ",", replacement: boundary, category: CategoryPunctuation, confidence: .8},
		pairedCapitalizationTestCorrector{model: capModel, target: "they", replacement: "They", confidence: confidence},
	}, nil, &fakeStore{}, "model", fastPolicy())
	svc.SetCapitalizationFix(true)
	return svc
}

type pairedCapitalizationTestCorrector struct {
	model                         Model
	target, replacement, category string
	confidence                    float64
}

func (c pairedCapitalizationTestCorrector) Name() Model { return c.model }

func (c pairedCapitalizationTestCorrector) Correct(_ context.Context, req Request) ([]Suggestion, error) {
	start := strings.Index(req.Text, c.target)
	if start < 0 || c.replacement == "" {
		return nil, nil
	}
	return []Suggestion{{
		Span: Span{start, start + len(c.target)}, Replacement: c.replacement,
		Replacements: []string{c.replacement, ";"}, Model: c.model, Category: c.category, Confidence: c.confidence,
	}}, nil
}

func TestServicePairedCapitalizationFlagAndStreaming(t *testing.T) {
	t.Parallel()
	const text = "We left, they stayed."
	var baseline []byte
	for _, mode := range []string{"default", "off", "on"} {
		t.Run(mode, func(t *testing.T) {
			svc := newPairedCapitalizationTestService(".", ModelGECToR, .9)
			if mode != "default" {
				svc.SetFastPathPairedCapitalization(mode == "on", .85)
			}
			svc.SetFastPathChatFilters(true)
			var previews []Correction
			res, err := svc.CorrectStaged(t.Context(), Request{Text: text}, func(preview Correction) {
				previews = append(previews, preview)
			})
			require.NoError(t, err)
			require.Len(t, previews, 2)
			require.Len(t, previews[0].Suggestions, 1)
			require.Equal(t, ".", previews[0].Suggestions[0].Replacement)
			require.Len(t, res.Suggestions, 1)
			if mode == "on" {
				require.Len(t, previews[1].Suggestions, 1)
				require.Equal(t, ". They", previews[1].Suggestions[0].Replacement)
				require.Equal(t, ". They", res.Suggestions[0].Replacement)
				return
			}
			require.Equal(t, ".", res.Suggestions[0].Replacement)
			require.Len(t, previews[1].Suggestions, 2)
			require.Equal(t, "They", previews[1].Suggestions[1].Replacement)
			wire, err := json.Marshal(append(previews, res))
			require.NoError(t, err)
			if mode == "default" {
				baseline = wire
			} else {
				require.Equal(t, baseline, wire)
			}
		})
	}
}

func TestServicePairedCapitalizationRebasesCachedCandidates(t *testing.T) {
	t.Parallel()
	svc := newPairedCapitalizationTestService(".", ModelGECToR, .99)
	svc.SetFastPathPairedCapitalization(true, .85)
	svc.SetSentenceCache(8)
	for _, prefix := range []string{"Morning. ", "Another café opened. "} {
		text := prefix + "We left, they stayed."
		result, err := svc.Correct(t.Context(), Request{Text: text})
		require.NoError(t, err)
		require.Len(t, result.Suggestions, 1)
		sg := result.Suggestions[0]
		require.NoError(t, sg.Span.ValidateText(text))
		require.Equal(t, ", they", text[sg.Span.Start:sg.Span.End])
		require.Equal(t, prefix+"We left. They stayed.", applyAll(text, result.Suggestions))
	}
	hits, _ := svc.sentenceCache.stats()
	require.Positive(t, hits)
}
