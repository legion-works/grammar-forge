package store

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/grammarforge/bridge/internal/prompt"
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
			words, ignoredWords, err := st.AutoVocabularyWords(t.Context(), correction.AutoVocabularyRules{MinFlags: 2, TypoGuard: test.guard})
			require.NoError(t, err)
			require.Zero(t, ignoredWords)
			require.Len(t, words, len(test.words))
			for _, word := range test.words {
				require.Contains(t, words, word)
			}
		})
	}
}

func TestAutoVocabularyWordsByIgnoredCorrections(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	spelling := func(original, candidate string) correction.EditRecord {
		return correction.EditRecord{Original: original, Replacement: candidate, RuleID: "SpellCheck", Model: correction.ModelHarper}
	}
	otherRule, gector := spelling("other", "pavilion"), spelling("other", "pavilion")
	otherRule.RuleID, gector.Model = "OtherRule", correction.ModelGECToR
	for _, message := range []struct {
		signal correction.Signal
		edits  []correction.EditRecord
	}{
		{correction.SignalIgnored, []correction.EditRecord{spelling("once", "pavilion"), spelling("ct", "cat")}},
		// A message can have a word two times, with two case forms or two candidates.
		{correction.SignalIgnored, []correction.EditRecord{
			spelling("repeat", "pavilion"), spelling("other", "pavilion"), spelling("repeat", "pavilion"),
			spelling("Éclat", "pavilion"), spelling("éclat", "precaution"),
		}},
		{correction.SignalIgnored, []correction.EditRecord{spelling("Éclat", "pavilion"), spelling("éclat", "precaution")}},
		{correction.SignalIgnored, []correction.EditRecord{spelling("Évor", "pavilion"), spelling("ct", "cat")}},
		{correction.SignalIgnored, []correction.EditRecord{spelling("ÉVOR", "precaution"), spelling("veto", "pavilion")}},
		{correction.SignalIgnored, []correction.EditRecord{spelling("veto", "pavilion"), otherRule, gector}},
		{correction.SignalAccepted, []correction.EditRecord{spelling("Veto", "pavilion")}},
		{correction.SignalIgnored, []correction.EditRecord{otherRule, gector}},
		{correction.SignalRejected, []correction.EditRecord{spelling("rejected", "pavilion"), spelling("once", "pavilion")}},
		{correction.SignalRejected, []correction.EditRecord{spelling("rejected", "pavilion"), spelling("flagged", "pavilion")}},
		{"", []correction.EditRecord{spelling("flagged", "pavilion"), spelling("flagged", "pavilion"), spelling("once", "pavilion")}},
	} {
		_, ids, err := st.LogCorrection(t.Context(), correction.Event{Edits: message.edits})
		require.NoError(t, err)
		for _, id := range ids {
			if message.signal != "" {
				require.NoError(t, st.LogSignal(t.Context(), id, message.signal, nil))
			}
		}
	}
	for _, test := range []struct {
		name    string
		rules   correction.AutoVocabularyRules
		words   []string
		ignored int
	}{
		{"one message", correction.AutoVocabularyRules{MinIgnored: 1}, []string{"ct", "once", "other", "repeat", "éclat", "évor"}, 6},
		{"two messages", correction.AutoVocabularyRules{MinIgnored: 2}, []string{"ct", "éclat", "évor"}, 3},
		{"three messages", correction.AutoVocabularyRules{MinIgnored: 3}, nil, 0},
		{"guard keeps a typo", correction.AutoVocabularyRules{MinIgnored: 2, TypoGuard: true}, []string{"éclat", "évor"}, 2},
		{"flags only", correction.AutoVocabularyRules{MinFlags: 3, TypoGuard: true}, []string{"flagged", "once", "éclat"}, 0},
		{"flags keep a typo", correction.AutoVocabularyRules{MinFlags: 2, TypoGuard: true}, []string{"flagged", "once", "rejected", "repeat", "éclat", "évor"}, 0},
		{"two rules", correction.AutoVocabularyRules{MinFlags: 3, TypoGuard: true, MinIgnored: 2}, []string{"flagged", "once", "éclat", "évor"}, 2},
		{"off", correction.AutoVocabularyRules{}, nil, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			words, ignored, err := st.AutoVocabularyWords(t.Context(), test.rules)
			require.NoError(t, err)
			require.Equal(t, test.words, slices.Sorted(maps.Keys(words)))
			require.Equal(t, test.ignored, ignored)
		})
	}
}

func TestAutoVocabularyTypoGuardForIgnoredWords(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		word, candidate string
		learned         bool
	}{
		{"windoow", "window", false},
		{"gadren", "garden", false},
		{"gargen", "garden", true},
		{"gadden", "garden", false},
		{"evert", "every", false},
		{"Cta", "cat", false},
		{"garen", "garden", false},
		{"cafée", "café", false},
		// A different letter makes a different word, but not if the two keys touch.
		{"wifi", "wife", true},
		{"tge", "the", true},
		{"sonoff", "snuff", true},
		{"aircons", "aircon's", true},
	} {
		t.Run(test.word, func(t *testing.T) {
			t.Parallel()
			st := newTestStore(t)
			for range 2 {
				_, ids, err := st.LogCorrection(t.Context(), correction.Event{Edits: []correction.EditRecord{
					{Original: test.word, Replacement: test.candidate, RuleID: "SpellCheck", Model: correction.ModelHarper},
				}})
				require.NoError(t, err)
				require.NoError(t, st.LogSignal(t.Context(), ids[0], correction.SignalIgnored, nil))
			}
			words, _, err := st.AutoVocabularyWords(t.Context(), correction.AutoVocabularyRules{MinIgnored: 2, TypoGuard: true})
			require.NoError(t, err)
			require.Equal(t, test.learned, len(words) == 1)
			words, _, err = st.AutoVocabularyWords(t.Context(), correction.AutoVocabularyRules{MinIgnored: 2})
			require.NoError(t, err)
			require.Len(t, words, 1, "guard off")
		})
	}
}

func TestAutoVocabularyTypoGuardForFlagsUsesTheLengthOfTheWord(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	for _, record := range [][2]string{{"colission", "collision"}, {"traefik", "traffic"}} {
		_, _, err := st.LogCorrection(t.Context(), correction.Event{Edits: []correction.EditRecord{
			{Original: record[0], Replacement: record[1], RuleID: "SpellCheck", Model: correction.ModelHarper},
		}})
		require.NoError(t, err)
	}
	words, _, err := st.AutoVocabularyWords(t.Context(), correction.AutoVocabularyRules{MinFlags: 1, TypoGuard: true})
	require.NoError(t, err)
	require.Equal(t, []string{"traefik"}, slices.Sorted(maps.Keys(words)))
}

type spellingCorrector struct{}

func (spellingCorrector) Name() correction.Model { return correction.ModelHarper }

func (spellingCorrector) Correct(_ context.Context, req correction.Request) ([]correction.Suggestion, error) {
	var suggestions []correction.Suggestion
	for _, edit := range [][2]string{{"ct", "cat"}, {"blorp", ""}} {
		word, candidate := edit[0], edit[1]
		start := strings.Index(strings.ToLower(req.Text), word)
		suggestions = append(suggestions, correction.Suggestion{
			Span: correction.Span{Start: start, End: start + len(word)}, Replacement: candidate, NoCandidate: candidate == "",
			Model: correction.ModelHarper, RuleID: "SpellCheck", Confidence: .95,
		})
	}
	return suggestions, nil
}

func TestIgnoredMarksHideAWordInEveryStageUntilAnAccept(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	svc := correction.NewService(prompt.New("chat_instruct"), []correction.Corrector{spellingCorrector{}}, nil, st, "test",
		correction.EscalationPolicy{MinConfidence: .7, MaxSentenceLen: 1000})
	rules := correction.AutoVocabularyRules{MinIgnored: 2}
	check := func(advisory bool, want int) []correction.Suggestion {
		t.Helper()
		var frames []correction.Correction
		final, err := svc.CorrectStaged(t.Context(), correction.Request{Text: "the Ct and Blorp.", Advisory: advisory},
			func(frame correction.Correction) { frames = append(frames, frame) })
		require.NoError(t, err)
		require.Len(t, frames, 1)
		require.Len(t, frames[0].Suggestions, want)
		require.Len(t, final.Suggestions, want)
		return final.Suggestions
	}
	var last []correction.Suggestion
	for range 2 {
		svc.StartAutoVocabulary(t.Context(), st, rules, time.Hour)
		last = check(true, 2)
		for _, suggestion := range last {
			require.NoError(t, svc.Signal(t.Context(), suggestion.ID, correction.SignalIgnored, nil))
		}
	}
	svc.StartAutoVocabulary(t.Context(), st, rules, time.Hour)
	check(false, 0)
	check(true, 0)

	require.NoError(t, svc.Signal(t.Context(), last[0].ID, correction.SignalAccepted, nil))
	check(false, 1)
	check(true, 1)
	svc.StartAutoVocabulary(t.Context(), st, rules, time.Hour)
	check(true, 1)
}

type wordCorrector struct {
	word  string
	fixes []string
}

func (wordCorrector) Name() correction.Model { return correction.ModelHarper }

func (c wordCorrector) Correct(_ context.Context, request correction.Request) ([]correction.Suggestion, error) {
	start := strings.Index(request.Text, c.word)
	return []correction.Suggestion{{
		Span: correction.Span{Start: start, End: start + len(c.word)}, Replacement: c.fixes[0], Replacements: c.fixes,
		Model: correction.ModelHarper, RuleID: "SpellCheck", Confidence: .95,
	}}, nil
}

// "nerved" has one different letter, and its key is adjacent. If the typo guard read it, the bridge would not learn "nerfed".
func TestNearerFirstWordDoesNotChangeWhichWordsAreLearned(t *testing.T) {
	t.Parallel()
	for name, rules := range map[string]correction.AutoVocabularyRules{
		"ignored": {MinIgnored: 2, TypoGuard: true}, "flags": {MinFlags: 2, TypoGuard: true},
	} {
		for _, tc := range []struct {
			corrector wordCorrector
			first     string
			marks     int
		}{
			{wordCorrector{"nerfed", []string{"need", "nerved"}}, "nerved", 0},
			{wordCorrector{"NERFED", []string{"need", "nerved"}}, "NERVED", 0},
			{wordCorrector{"cahce", []string{"cache", "chance"}}, "cache", 1},
		} {
			t.Run(name+" "+tc.corrector.word, func(t *testing.T) {
				t.Parallel()
				st := newTestStore(t)
				svc := correction.NewService(prompt.New("chat_instruct"), []correction.Corrector{tc.corrector}, nil, st, "test",
					correction.EscalationPolicy{MinConfidence: .7, MaxSentenceLen: 1000})
				request := correction.Request{Text: "They use " + tc.corrector.word + " here."}
				for range 2 {
					result, err := svc.Correct(t.Context(), request)
					require.NoError(t, err)
					require.Len(t, result.Suggestions, 1)
					require.Equal(t, tc.first, result.Suggestions[0].Replacement)
					require.NoError(t, svc.Signal(t.Context(), result.Suggestions[0].ID, correction.SignalIgnored, nil))
				}
				words, _, err := st.AutoVocabularyWords(t.Context(), rules)
				require.NoError(t, err)
				require.Len(t, words, 1-tc.marks)
				svc.StartAutoVocabulary(t.Context(), st, rules, time.Hour)
				result, err := svc.Correct(t.Context(), request)
				require.NoError(t, err)
				require.Len(t, result.Suggestions, tc.marks)
			})
		}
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
