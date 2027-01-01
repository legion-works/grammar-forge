//go:build cgo

package harperffi

import (
	"regexp"
	"strings"

	"github.com/grammarforge/bridge/internal/correction"
)

const missingApostropheRule = "MissingApostrophe"

// Harper does not find these errors, because each word alone is correct.
var (
	sakePhrase = regexp.MustCompile(`(?i)\bfor[ \t]+(fucks?|god|christ|heaven|pity)[ \t]+sake\b`)
	// "The worker grabs the lock, lets go of it" is correct, thus the word must be the first one of a sentence,
	// and a verb must come after it.
	letsPhrase = regexp.MustCompile(`(?i)(?:^|[.!?]\s+)(lets)[ \t]+(?:see|try|go|get|start|stop|check|look|take|make|do|give|keep|move|run|talk|use|test|wait|find)\b`)
)

func missingApostrophes(text string) []correction.Suggestion {
	var found []correction.Suggestion
	for _, phrase := range []*regexp.Regexp{sakePhrase, letsPhrase} {
		for _, match := range phrase.FindAllStringSubmatchIndex(text, -1) {
			span := correction.Span{Start: match[2], End: match[3]}
			if next, _, _ := strings.Cut(strings.TrimLeft(text[match[1]:], " \t"), " "); strings.EqualFold(next, "of") {
				continue // "Lets go of the lock."
			}
			word := text[span.Start:span.End]
			stem, mark := word, "'s"
			if last := word[len(word)-1:]; strings.EqualFold(last, "s") {
				stem, mark = word[:len(word)-1], "'"+last
			} else if word == strings.ToUpper(word) {
				mark = "'S"
			}
			found = append(found, correction.Suggestion{
				Span: span, Replacement: stem + mark, Replacements: []string{stem + mark},
				Message: "An apostrophe is missing.", Model: correction.ModelHarper, RuleID: missingApostropheRule, Confidence: 0.95,
			})
		}
	}
	return found
}
