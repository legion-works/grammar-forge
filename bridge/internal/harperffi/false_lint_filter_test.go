//go:build cgo

package harperffi

import (
	"testing"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/stretchr/testify/require"
)

func TestHarperKeepsCorrectText(t *testing.T) {
	h := NewWithOptions(Options{Markdown: true, Dialect: dialectBritish})
	t.Cleanup(h.Close)
	for _, tc := range []struct {
		name, text, rule string
		flagged          bool
	}{
		{"hyphenated prefix", "My co-workers took a non-stop flight.", "DisjointPrefixes", false},
		{"separate prefix", "They work at the fore front of science.", "DisjointPrefixes", true},
		{"you guys", "Why are you guys helping her?", "PronounVerbAgreement", false},
		{"wrong verb form", "He have a really nice house.", "PronounVerbAgreement", true},
		{"question with there", "Is there water in the fridge?", "ThereToTheir", false},
		{"place after be", "I have to be there tomorrow morning.", "ThereToTheir", false},
		{"wrong there", "The students forgot there backpacks.", "ThereToTheir", true},
		{"space before dash", "Restart the bridge -", "Spaces", false},
		{"space before ellipsis", "That was good ...", "Spaces", false},
		{"space before opening quote", "Open the file \"", "Spaces", false},
		{"space before question mark", "What do you think ?", "Spaces", true},
		{"space before full stop", "I like it .", "Spaces", true},
		{"two spaces", "Run  the tests.", "Spaces", true},
		{"look", "Take a look at the log, then have a look at the config.", "HaveTakeALook", false},
		{"number range", "Wait 3-5 seconds before the retry.", "NumericRangeEnDash", false},
		{"regional word", "I love our soccer team.", "Regionalisms", false},
		{"and also", "It is cheap and also safe.", "AvoidAndAlso", false},
		{"all of the", "Run all of the tests.", "CondenseAllThe", false},
		{"three dots", "I think... we should go.", "UseEllipsisCharacter", false},
		{"two dots", "Well.. I do not know.", "EllipsisLength", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := h.Correct(t.Context(), correction.Request{Text: tc.text})
			require.NoError(t, err)
			flagged := false
			for _, suggestion := range got {
				flagged = flagged || suggestion.RuleID == tc.rule
			}
			require.Equal(t, tc.flagged, flagged, "%+v", got)
		})
	}
}
