package correction

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Signals from before and after the change of the deletion span must give one key.
func TestWordPairOfADeletion(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text, deleted, original string
	}{
		{"in the end", "the", "the"},
		{"in the end", " the", "the"},
		{"The end", "The", "The"},
		{"The end", "The ", "The"},
		{"Go.\nThe end", "The ", "The"},
		{"Of all good things", "all ", "all"},
	} {
		start := strings.Index(tc.text, tc.deleted)
		original, suggestion := WordPair(tc.text, Span{start, start + len(tc.deleted)}, "")
		require.Equal(t, tc.original, original, "%q", tc.deleted)
		require.Empty(t, suggestion, "%q", tc.deleted)
	}
	original, suggestion := WordPair("a setup here", Span{5, 5}, " ")
	require.Equal(t, [2]string{"setup", "set up"}, [2]string{original, suggestion})
}

func TestDeletedDictionaryWordStays(t *testing.T) {
	t.Parallel()
	svc := NewService(fakePB{}, []Corrector{fakeCorrector{name: "gector", sugs: []Suggestion{
		{Span: Span{2, 9}, Model: ModelGECToR, RuleID: "GECTOR_DELETE", Confidence: .9},
	}}}, nil, &fakeStore{}, "m", fastPolicy())
	svc.SetWordAllowlist(fakeAllowlist{words: map[string]bool{"lekker": true}})
	got, err := svc.Correct(t.Context(), Request{Text: "my lekker braai"})
	require.NoError(t, err)
	require.Empty(t, got.Suggestions)
}
