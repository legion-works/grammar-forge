//go:build cgo

package harperffi

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/grammarforge/bridge/internal/correction"
)

func TestMissingApostrophes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ text, want string }{
		{"Stop it, for fuck sake.", "Stop it, for fuck's sake."},
		{"for fucks sake, not again", "for fuck's sake, not again"},
		{"FOR GOD SAKE", "FOR GOD'S SAKE"},
		{"For christ sake do it, for god sake", "For christ's sake do it, for god's sake"},
		{"lets go", "let's go"},
		{"Yes. Lets try it", "Yes. Let's try it"},
		{"ok.\nlets see", "ok.\nlet's see"},
		{"LETS GO", "LET'S GO"},
		{"Café! lets check", "Café! let's check"},
		{"The worker grabs the lock, lets go of it and exits.", "The worker grabs the lock, lets go of it and exits."},
		{"for goodness sake", "for goodness sake"},
		{"lets go  of the lock", "lets go  of the lock"},
		{"lets go offline", "let's go offline"},
		{"The button lets you go back.", "The button lets you go back."},
		{"The rule lets start times overlap.", "The rule lets start times overlap."},
		{"It lets go of the rope.", "It lets go of the rope."},
		{"lets you see it", "lets you see it"},
		{"for the sake of it", "for the sake of it"},
		{"for god's sake", "for god's sake"},
		{"", ""},
	} {
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()
			repaired, shift := tc.text, 0
			for _, suggestion := range missingApostrophes(tc.text) {
				repaired = repaired[:suggestion.Span.Start+shift] + suggestion.Replacement + repaired[suggestion.Span.End+shift:]
				shift += len(suggestion.Replacement) - (suggestion.Span.End - suggestion.Span.Start)
			}
			require.Equal(t, tc.want, repaired)
		})
	}
}

func TestHarperReportsMissingApostrophes(t *testing.T) {
	h := New()
	t.Cleanup(h.Close)
	got, err := h.Correct(t.Context(), correction.Request{Text: "Stop it for fuck sake."})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, missingApostropheRule, got[0].RuleID)
	require.Equal(t, "fuck's", got[0].Replacement)
	got, err = h.Correct(t.Context(), correction.Request{Text: "We are late. lets go now."})
	require.NoError(t, err)
	require.NotEmpty(t, got)
	require.Equal(t, "let's", got[0].Replacement, "before the capital letter of Harper")

	for _, opts := range []Options{{DisabledRules: []string{missingApostropheRule}}, {MaxInputLen: 5}} {
		h := NewWithOptions(opts)
		t.Cleanup(h.Close)
		got, err := h.Correct(t.Context(), correction.Request{Text: "Stop it for fuck sake."})
		require.NoError(t, err)
		require.Empty(t, got)
		require.Empty(t, h.UnknownRuleOverrides().DisabledRules)
	}
}
