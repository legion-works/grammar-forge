//go:build cgo

package harperffi

import (
	"strings"

	"github.com/grammarforge/bridge/internal/correction"
)

// isKnownFalseLint reports a lint on correct text from a rule that is useful
// on other text.
func isKnownFalseLint(ruleID, text string, span correction.Span, replacement string) bool {
	original := text[span.Start:span.End]
	switch ruleID {
	case "DisjointPrefixes":
		// "co-worker" and "coworker" are both correct. "co worker" is not.
		return strings.Contains(original, "-")
	case "PronounVerbAgreement":
		// Harper reads "guys" in "you guys" as a verb.
		return strings.EqualFold(original, "guys")
	case "Spaces":
		return replacement == "" && !startsClosingPunctuation(text[span.End:])
	case "ThereToTheir":
		// "Is there water" and "be there tomorrow" are correct.
		return followsFormOfBe(text[:span.Start])
	default:
		return false
	}
}

// Harper removes the space before each last mark of a sentence. That is
// incorrect for a dash, a slash, an opening quotation mark, and an ellipsis.
func startsClosingPunctuation(after string) bool {
	return after != "" && strings.ContainsRune(".,;:?!)]", rune(after[0])) && !strings.HasPrefix(after, "..")
}

func followsFormOfBe(before string) bool {
	words := strings.Fields(before)
	if len(words) == 0 {
		return false
	}
	switch strings.ToLower(words[len(words)-1]) {
	case "be", "been", "am", "is", "are", "was", "were":
		return true
	default:
		return false
	}
}
