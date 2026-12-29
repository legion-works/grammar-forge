package correction

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SetFastPathSkipUnfinishedWord hides SpellCheck and GECToR suggestions for a word at the end of the
// request text that can still become a dictionary word. It uses the fast corrector that is a LongerWordFinder.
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

// SetFastPathSkipNameSpelling hides SpellCheck suggestions for a capitalized word that is not near a dictionary word.
// Call this method before the service accepts requests.
func (s *Service) SetFastPathSkipNameSpelling(enabled bool) {
	s.skipNameSpelling = enabled
}

// SetFastPathChatSkipDistantSpelling hides SpellCheck suggestions in chat messages for a word that is not near
// a dictionary word. Call this method before the service accepts requests.
func (s *Service) SetFastPathChatSkipDistantSpelling(enabled bool) {
	s.skipDistantSpelling = enabled
}

// spellingNoiseFilter keeps its decisions for one request. A user-dictionary reload can change the
// dictionary answer during the request, but the score, the stored text, and the stored edits must agree.
//
// The filter needs the full request text. A cached sentence can occur in a different text,
// thus the sentence cache must not keep these decisions.
type spellingNoiseFilter struct {
	service          *Service
	text             string
	skipDistant      bool
	hiddenSpelling   map[Span]bool
	userWords        []string
	userFixes        map[Span]bool
	lastWordDecided  bool
	lastWordIsPrefix bool
}

func (s *Service) newSpellingNoiseFilter(req Request) *spellingNoiseFilter {
	return &spellingNoiseFilter{
		service: s, text: req.Text, hiddenSpelling: make(map[Span]bool), userFixes: make(map[Span]bool),
		skipDistant: s.skipDistantSpelling && isChatSource(req.Source),
	}
}

func (f *spellingNoiseFilter) filter(suggestions []Suggestion) []Suggestion {
	if f.service.longerWords == nil && !f.service.skipNonProseSpelling && !f.service.skipNameSpelling && !f.skipDistant &&
		f.service.allowlist == nil {
		return suggestions
	}
	return filterSuggestions(suggestions, f.hides)
}

// dropUnfinishedGECToR must run before the merge. Otherwise a hidden GECToR edit can remove
// a visible Harper edit that it overlaps.
func (f *spellingNoiseFilter) dropUnfinishedGECToR(suggestions []Suggestion) []Suggestion {
	return filterSuggestions(suggestions, func(suggestion Suggestion) bool {
		return suggestion.Model == ModelGECToR && f.hides(suggestion)
	})
}

func (f *spellingNoiseFilter) hides(suggestion Suggestion) bool {
	if suggestion.Model == ModelGECToR {
		// GECToR reads an unfinished word as an incorrect word.
		return suggestion.Span.End == len(f.text) && f.endsWithUnfinishedWord()
	}
	if suggestion.RuleID != "SpellCheck" {
		return false
	}
	hidden, decided := f.hiddenSpelling[suggestion.Span]
	if !decided {
		hidden = f.service.isSpellingNoise(f.text, suggestion) || (f.skipDistant && isDistantSpelling(f.text, suggestion))
		f.hiddenSpelling[suggestion.Span] = hidden
	}
	return hidden
}

// endsWithUnfinishedWord finds the word in the text because a GECToR span can cover more or less than one word.
func (f *spellingNoiseFilter) endsWithUnfinishedWord() bool {
	if !f.lastWordDecided {
		f.lastWordDecided = true
		word := lastWord(f.text)
		f.lastWordIsPrefix = f.service.longerWords != nil && word != "" && f.service.longerWords.HasLongerWord(word)
	}
	return f.lastWordIsPrefix
}

// These characters can be an apostrophe or a quotation mark.
const quotationMarks = "'‘’"

// lastWord gives an empty result for a word in closed quotation marks, because that word is finished.
func lastWord(text string) string {
	before := strings.TrimRightFunc(text, func(r rune) bool {
		return unicode.IsLetter(r) || strings.ContainsRune(quotationMarks, r)
	})
	word := text[len(before):]
	unquoted := strings.TrimLeft(word, quotationMarks)
	endsWithMark := strings.TrimRight(unquoted, quotationMarks) != unquoted
	if endsWithMark && (unquoted != word || endsInsideQuotation(before)) {
		return ""
	}
	return unquoted
}

// endsInsideQuotation finds an opening mark by its position, because an apostrophe can be the same character.
func endsInsideQuotation(text string) bool {
	open := false
	previous := ' '
	for i, r := range text {
		if strings.ContainsRune(quotationMarks, r) {
			next, _ := utf8.DecodeRuneInString(text[i+utf8.RuneLen(r):])
			switch {
			case !unicode.IsLetter(next):
				open = false
			case unicode.IsSpace(previous) || unicode.Is(unicode.Ps, previous):
				open = true
			}
		}
		previous = r
	}
	return open
}

func (s *Service) isSpellingNoise(text string, suggestion Suggestion) bool {
	span := suggestion.Span
	if span.ValidateText(text) != nil {
		return false
	}
	if s.longerWords != nil && span.End == len(text) && s.longerWords.HasLongerWord(text[span.Start:]) {
		return true
	}
	if s.skipNonProseSpelling && isNonProseWord(text, span) {
		return true
	}
	if s.allowlist != nil && s.allowlist.Contains(withoutPossessive(text[span.Start:span.End])) {
		return true
	}
	return s.skipNameSpelling && isUnknownName(text[span.Start:span.End], suggestion)
}

// isUnknownName finds a capitalized word for which each fix changes two or more letters and more than
// a quarter of the word. A typo usually stays nearer to the correct word, but the nearest
// dictionary word to a name is a different word, such as "Known" for "Knysna".
// A word without a fix has no near dictionary word, thus it is also a name.
func isUnknownName(word string, suggestion Suggestion) bool {
	word = withoutPossessive(word)
	if !isCapitalizedWord(word) {
		return false
	}
	fixes := suggestion.Replacements
	if len(fixes) == 0 && !suggestion.NoCandidate {
		fixes = []string{suggestion.Replacement}
	}
	for _, fix := range fixes {
		fix = withoutPossessive(fix)
		if !isShortASCIISpellingWord(fix) {
			return false
		}
		if distance := spellingEditDistance(word, fix); distance < 2 || 4*distance <= len(word) {
			return false
		}
	}
	return true
}

// isDistantSpelling finds a word that no small typing error can make from its fixes, such as "sonoff" with the
// fix "snuff". In a chat message this is usually a name, a command, or a word of a different language.
func isDistantSpelling(text string, suggestion Suggestion) bool {
	if suggestion.Span.ValidateText(text) != nil {
		return false
	}
	word := withoutPossessive(text[suggestion.Span.Start:suggestion.Span.End])
	if !isShortASCIISpellingWord(word) {
		return false
	}
	fixes := suggestion.Replacements
	if len(fixes) == 0 && !suggestion.NoCandidate {
		fixes = []string{suggestion.Replacement}
	}
	return !slices.ContainsFunc(fixes, func(fix string) bool {
		fix = withoutPossessive(fix)
		// The distance calculation reads only ASCII letters. Keep a fix with an accent, such as "café" for "cafe".
		return IsNearSpelling(word, fix) || !isShortASCIISpellingWord(lettersAndDigits(fix))
	})
}

// IsNearSpelling is true if fix can be the word that the user wanted to type. The letter case, spaces, and
// apostrophes make no difference. For more than three letters, the limit is one edit, or a quarter of the word.
// In a shorter word, one changed letter usually makes a different word, thus only an exchange of two adjacent letters
// or, with three letters, a missing letter is near.
func IsNearSpelling(word, fix string) bool {
	word, fix = strings.ToLower(lettersAndDigits(word)), strings.ToLower(lettersAndDigits(fix))
	if word == fix {
		return true
	}
	if !isShortASCIISpellingWord(word) || !isShortASCIISpellingWord(fix) {
		return false
	}
	distance := spellingEditDistance(word, fix)
	if len(word) > 3 {
		return distance == 1 || 4*distance <= len(word)
	}
	return distance == 1 && (isSpellingSlip(word, fix) && len(fix) == len(word) || len(word) == 3 && len(fix) == 4)
}

// isSpellingSlip is true if one letter too many, one letter too few, or an exchange of two adjacent letters
// makes word from fix.
func isSpellingSlip(word, fix string) bool {
	if spellingEditDistance(word, fix) != 1 {
		return false
	}
	if len(word) != len(fix) {
		return true
	}
	differences := 0
	for i := range len(word) {
		if word[i] != fix[i] {
			differences++
		}
	}
	return differences == 2
}

func withoutPossessive(word string) string {
	for _, ending := range []string{"'s", "’s", "'S", "’S"} {
		if base, ok := strings.CutSuffix(word, ending); ok {
			return base
		}
	}
	return word
}

// A word with more than one capital letter is an abbreviation or an identifier, not a usual name.
func isCapitalizedWord(word string) bool {
	return isShortASCIISpellingWord(word) && unicode.IsUpper(rune(word[0])) && strings.ToLower(word[1:]) == word[1:]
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
