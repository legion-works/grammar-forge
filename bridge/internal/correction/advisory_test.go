package correction

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFinalizeDropsInvalidAdvisoryAndLogsCorrection(t *testing.T) {
	t.Parallel()
	const text = "Café zzzz."
	store := &fakeStore{}
	service := NewService(fakePB{}, nil, nil, store, "test", EscalationPolicy{})
	candidates := correctionCandidates{
		suggestions:        []Suggestion{{Span: Span{Start: 6, End: 10}, Replacement: "word", Model: ModelHarper}},
		advisoryCandidates: []Suggestion{{Span: Span{Start: 4, End: 5}, NoCandidate: true, Model: ModelHarper}},
	}
	result, err := service.finalize(t.Context(), Request{Text: text, Advisory: true}, candidates)
	require.NoError(t, err)
	require.Len(t, result.Suggestions, 1)
	require.Positive(t, result.Suggestions[0].ID)
	require.EqualValues(t, 1, store.count)
	require.Len(t, store.lastEvent.Edits, 1)
	require.Equal(t, "Café word.", store.lastEvent.Suggestion)
}

func TestFinalizeSuppressesRejectedAdvisoryPair(t *testing.T) {
	t.Parallel()
	store := &fakeSuppressionStore{
		fakeStore: &fakeStore{},
		data:      PersonalizationData{Rejected: []EditPair{{Original: "zzzz", Suggestion: "tree", Count: 3}}},
	}
	service := NewService(fakePB{}, nil, nil, store, "test", EscalationPolicy{})
	suppressor := NewRejectSuppressor(store, time.Minute)
	service.SetRejectSuppressor(suppressor)
	ctx := t.Context()
	require.Eventually(t, func() bool {
		return suppressor.Suppressed(ctx, "zzzz", "tree")
	}, time.Second, 5*time.Millisecond)
	candidates := correctionCandidates{
		advisoryCandidates: []Suggestion{
			{Span: Span{Start: 0, End: 4}, Replacement: "tree", Replacements: []string{"tree", "book"}, Model: ModelHarper},
			{Span: Span{Start: 5, End: 9}, NoCandidate: true, Model: ModelHarper},
		},
	}
	result, err := service.finalize(ctx, Request{Text: "zzzz xxxx.", Advisory: true}, candidates)
	require.NoError(t, err)
	require.Len(t, result.Suggestions, 1)
	require.Equal(t, candidates.advisoryCandidates[1].Span, result.Suggestions[0].Span)
	require.Len(t, store.lastEvent.Edits, 1)
	require.Equal(t, "xxxx", store.lastEvent.Edits[0].Original)
}
