package store

import (
	"testing"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/stretchr/testify/require"
)

func TestAutoVocabularyWords(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	tests := []struct {
		original, candidate, rule, signal string
		model                             correction.Model
		count                             int
	}{
		{"Évor", "evidence", "SpellCheck", "", correction.ModelHarper, 1},
		{"évor", "", "SpellCheck", "", correction.ModelHarper, 1},
		{"single", "silk", "SpellCheck", "", correction.ModelHarper, 1},
		{"single", "silk", "OtherRule", "", correction.ModelHarper, 2},
		{"single", "silk", "SpellCheck", "", correction.ModelGECToR, 2},
		{"VETO", "evidence", "SpellCheck", "accepted", correction.ModelHarper, 1},
		{"veto", "evidence", "SpellCheck", "", correction.ModelHarper, 2},
		{"RETAIN", "precaution", "OtherRule", "accepted", correction.ModelHarper, 1},
		{"retain", "precaution", "SpellCheck", "rejected", correction.ModelHarper, 1},
		{"retain", "precaution", "SpellCheck", "ignored", correction.ModelHarper, 1},
		{"cit", "CAT", "SpellCheck", "", correction.ModelHarper, 1},
		{"cit", "pavilion", "SpellCheck", "", correction.ModelHarper, 1},
		{"ct", "cat", "SpellCheck", "", correction.ModelHarper, 2},
		{"caat", "cat", "SpellCheck", "", correction.ModelHarper, 2},
		{"cta", "cat", "SpellCheck", "", correction.ModelHarper, 2},
		{"czr", "cat", "SpellCheck", "", correction.ModelHarper, 2},
		{"same", "SAME", "SpellCheck", "", correction.ModelHarper, 2},
		{"x", "", "SpellCheck", "", correction.ModelHarper, 2},
	}
	for _, test := range tests {
		for range test.count {
			_, err := st.db.ExecContext(t.Context(), `INSERT INTO edits
				(correction_id, span_start, span_end, original, replacement, rule_id, model, signal)
				VALUES (0, 0, ?, ?, ?, ?, ?, NULLIF(?, ''))`, len(test.original),
				test.original, test.candidate, test.rule, test.model, test.signal)
			require.NoError(t, err)
		}
	}
	for _, test := range []struct {
		name  string
		guard bool
		words []string
	}{
		{"unguarded", false, []string{"évor", "retain", "cit", "ct", "caat", "cta", "czr", "same", "x"}},
		{"guarded", true, []string{"évor", "retain", "czr", "x"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			words, err := st.AutoVocabularyWords(t.Context(), 2, test.guard)
			require.NoError(t, err)
			require.Len(t, words, len(test.words))
			for _, word := range test.words {
				require.Contains(t, words, word)
			}
		})
	}
}

func TestLogAutoVocabularyAcceptReturnsOriginalOnlyForSpellCheck(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	_, ids, err := st.LogCorrection(t.Context(), correction.Event{Original: "Florp", Edits: []correction.EditRecord{
		{Original: "Florp", SpanEnd: 5, RuleID: "SpellCheck", Model: correction.ModelHarper},
		{Original: "Florp", SpanEnd: 5, RuleID: "OtherRule", Model: correction.ModelHarper},
	}})
	require.NoError(t, err)
	replacement := "floor"
	for i, id := range append(ids, int64(999)) {
		word, err := st.LogAutoVocabularyAccept(t.Context(), id, &replacement)
		require.NoError(t, err)
		if i == 0 {
			require.Equal(t, "Florp", word)
		} else {
			require.Empty(t, word)
		}
	}
	var signal, applied string
	require.NoError(t, st.db.QueryRowContext(t.Context(), `SELECT signal, applied_replacement FROM edits WHERE id = ?`, ids[0]).Scan(&signal, &applied))
	require.Equal(t, "accepted", signal)
	require.Equal(t, replacement, applied)
}
