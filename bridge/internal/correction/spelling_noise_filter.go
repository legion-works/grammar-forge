package correction

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// SetFastPathSkipUnfinishedWord hides SpellCheck suggestions for a word at the end of the request
// text that can still become a dictionary word. It uses the fast corrector that is a LongerWordFinder.
// Call this method before the service accepts requests.
func (s *Service) SetFastPathSkipUnfinishedWord(enabled bool) {
	s.longerWords = nil
	if !enabled {
		return
	}
	for _, corrector := range s.fast {
		if finder, ok := corrector.(LongerWordFinder); ok {
			s.longerWords = finder
			return
		}
	}
}

// SetFastPathSkipNonProseSpelling hides SpellCheck suggestions for parts of names, paths, flags, and code.
// Call this method before the service accepts requests.
func (s *Service) SetFastPathSkipNonProseSpelling(enabled bool) {
	s.skipNonProseSpelling = enabled
}

// filterSpellingNoise needs the full request text. A cached sentence can occur in a different text,
// thus the sentence cache must not keep these decisions.
func (s *Service) filterSpellingNoise(text string, normal, combined []Suggestion) ([]Suggestion, []Suggestion) {
	if s.longerWords == nil && !s.skipNonProseSpelling {
		return normal, combined
	}
	// A user-dictionary reload can change the answer between the two lists. The score and the
	// stored text come from normal, and the stored edits come from combined.
	decisions := make(map[Span]bool)
	drop := func(suggestion Suggestion) bool {
		if suggestion.RuleID != "SpellCheck" {
			return false
		}
		hidden, decided := decisions[suggestion.Span]
		if !decided {
			hidden = s.isSpellingNoise(text, suggestion.Span)
			decisions[suggestion.Span] = hidden
		}
		return hidden
	}
	return filterSuggestions(normal, drop), filterSuggestions(combined, drop)
}

func (s *Service) isSpellingNoise(text string, span Span) bool {
	if span.ValidateText(text) != nil {
		return false
	}
	if s.longerWords != nil && span.End == len(text) && s.longerWords.HasLongerWord(text[span.Start:]) {
		return true
	}
	return s.skipNonProseSpelling && isNonProseWord(text, span)
}

func isNonProseWord(text string, span Span) bool {
	var previous rune
	for _, r := range text[span.Start:span.End] {
		if r == '_' || unicode.IsDigit(r) || (unicode.IsLower(previous) && unicode.IsUpper(r)) {
			return true
		}
		previous = r
	}
	return marksNonProseBefore(text[:span.Start]) || marksNonProseAfter(text[span.End:])
}

func marksNonProseBefore(before string) bool {
	last, size := utf8.DecodeLastRuneInString(before)
	switch last {
	case '/', '\\', '@', '#', '=', '~', '$', '_':
		return true
	case '.':
		// A full stop directly before a word joins two parts or starts a dotfile name.
		// A sentence without a space after its full stop is an accepted loss.
		return true
	case ':':
		return !endsAtSpace(before[:len(before)-size])
	case '-':
		// A hyphen between two words is prose.
		preceding := strings.TrimRight(before, "-")
		return len(before)-len(preceding) <= 2 && endsAtSpace(preceding)
	default:
		return false
	}
}

// The start of the text has the same effect as a space.
func endsAtSpace(before string) bool {
	last, _ := utf8.DecodeLastRuneInString(before)
	return before == "" || unicode.IsSpace(last)
}

func marksNonProseAfter(after string) bool {
	first, size := utf8.DecodeRuneInString(after)
	switch first {
	case '/', '\\', '_', '=', '[', '@':
		return true
	case '(':
		return !startsWithOptionalPlural(after)
	case '.', ':':
		next, _ := utf8.DecodeRuneInString(after[size:])
		return unicode.IsLetter(next) || unicode.IsDigit(next)
	default:
		return false
	}
}

func startsWithOptionalPlural(after string) bool {
	for _, plural := range []string{"(s)", "(es)"} {
		if len(after) >= len(plural) && strings.EqualFold(after[:len(plural)], plural) {
			return true
		}
	}
	return false
}
