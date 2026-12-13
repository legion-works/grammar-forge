package correction

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type autoVocabularyTestStore struct {
	fakeStore
	reads   int
	accepts int
}

func (st *autoVocabularyTestStore) AutoVocabularyWords(context.Context, int, bool) (map[string]struct{}, error) {
	st.reads++
	return map[string]struct{}{"florp": {}, "blorp": {}, "we": {}}, nil
}

func (st *autoVocabularyTestStore) LogAutoVocabularyAccept(ctx context.Context, id int64, replacement *string) (string, error) {
	st.accepts++
	return "Florp", st.LogSignal(ctx, id, SignalAccepted, replacement)
}

func TestAutoVocabularyFiltersNormalAndAdvisoryInEveryStage(t *testing.T) {
	t.Parallel()
	st := &autoVocabularyTestStore{}
	fast := fakeCorrector{name: string(ModelHarper), sugs: []Suggestion{
		{Span: Span{0, 2}, Replacement: "We", Model: ModelHarper, RuleID: "OtherRule", Confidence: .95},
		{Span: Span{3, 8}, Replacement: "floor", Model: ModelHarper, RuleID: "SpellCheck", Confidence: .95},
		{Span: Span{9, 14}, NoCandidate: true, Model: ModelHarper, RuleID: "SpellCheck", Confidence: .95},
		{Span: Span{15, 18}, NoCandidate: true, Model: ModelHarper, RuleID: "SpellCheck", Confidence: .95},
	}}
	svc := NewService(fakePB{}, []Corrector{fast}, nil, st, "test", fastPolicy())
	svc.StartAutoVocabulary(t.Context(), st, 2, true, time.Hour)
	for _, advisory := range []bool{false, true} {
		check := func(result Correction) {
			t.Helper()
			want := []Span{{0, 2}}
			if advisory {
				want = append(want, Span{15, 18})
			}
			var spans []Span
			for _, suggestion := range result.Suggestions {
				spans = append(spans, suggestion.Span)
			}
			require.Equal(t, want, spans)
		}
		var frames []Correction
		final, err := svc.CorrectStaged(t.Context(), Request{Text: "we FLORP blorp zzz.", Advisory: advisory}, func(frame Correction) {
			frames = append(frames, frame)
		})
		require.NoError(t, err)
		require.Len(t, frames, 1)
		check(frames[0])
		check(final)
		require.Equal(t, "We FLORP blorp zzz.", st.lastEvent.Suggestion)
	}
}

func TestAutoVocabularyAcceptRestoresCachedSpellingSuggestion(t *testing.T) {
	t.Parallel()
	st := &autoVocabularyTestStore{}
	fast := fakeCorrector{name: string(ModelHarper), sugs: []Suggestion{
		{Span: Span{0, 5}, Replacement: "floor", Model: ModelHarper, RuleID: "SpellCheck", Confidence: .95},
	}}
	svc := NewService(fakePB{}, []Corrector{fast}, nil, st, "test", fastPolicy())
	svc.SetSentenceCache(16)
	svc.StartAutoVocabulary(t.Context(), st, 2, true, time.Hour)
	req := Request{Text: "Florp is here. Blorp is here."}
	before, err := svc.Correct(t.Context(), req)
	require.NoError(t, err)
	require.Empty(t, before.Suggestions)
	require.NoError(t, svc.Signal(t.Context(), 7, SignalRejected, nil))
	stillSuppressed, err := svc.Correct(t.Context(), req)
	require.NoError(t, err)
	require.Empty(t, stillSuppressed.Suggestions)
	require.NoError(t, svc.Signal(t.Context(), 7, SignalAccepted, nil))
	after, err := svc.Correct(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, after.Suggestions, 1)
	require.Equal(t, "SpellCheck", after.Suggestions[0].RuleID)
	require.Equal(t, 1, st.accepts)
	require.Equal(t, 1, st.reads)
	hits, _ := svc.sentenceCache.stats()
	require.Positive(t, hits)
}

func TestAutoVocabularyOffDoesNotQueryStore(t *testing.T) {
	t.Parallel()
	st := &autoVocabularyTestStore{}
	svc := NewService(fakePB{}, []Corrector{fakeCorrector{name: string(ModelHarper)}}, nil, st, "test", fastPolicy())
	svc.StartAutoVocabulary(t.Context(), st, 0, true, time.Hour)
	_, err := svc.Correct(t.Context(), Request{Text: "Florp."})
	require.NoError(t, err)
	require.NoError(t, svc.Signal(t.Context(), 7, SignalAccepted, nil))
	require.Zero(t, st.reads)
	require.Zero(t, st.accepts)
	svc.StartAutoVocabulary(t.Context(), st, 2, true, time.Hour)
	require.Equal(t, 1, st.reads)
}
