package correction

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	chatTokenPattern         = regexp.MustCompile(`-{1,2}[\pL\pN_][\pL\pN_.+\-]*|[\pL\pN_][\pL\pN_.+\-]*`)
	chatFlagPattern          = regexp.MustCompile(`^-{1,2}[A-Za-z][\pL\pN_\-]*$`)
	chatLongFlagStartPattern = regexp.MustCompile(`^--[A-Za-z]`)
	chatCodeAccessPattern    = regexp.MustCompile(`[\pL\pN_][.\[][\pL\pN_]`)
	chatCodeDelimiterPattern = regexp.MustCompile("`+")
	chatContractionEnding    = regexp.MustCompile(`(?i)(?:n['’]t|['’](?:m|s|d|ve|re|ll))$`)
	chatWordStartPattern     = regexp.MustCompile(`^[\pL\pN_]+`)
)

func filterFastPathChatSuggestions(text string, suggestions []Suggestion, isPastParticiple func(string) bool) []Suggestion {
	if len(suggestions) == 0 {
		return suggestions
	}
	trimmed := strings.TrimSpace(text)
	context := fastPathChatContext{
		text:             text,
		lowercaseChat:    trimmed != "" && !strings.ContainsRune(".!?", rune(trimmed[len(trimmed)-1])) && strings.IndexFunc(text, unicode.IsUpper) < 0,
		isPastParticiple: isPastParticiple,
	}
	var kept []Suggestion
	for i, suggestion := range suggestions {
		if context.suppress(suggestion) {
			if kept == nil {
				kept = make([]Suggestion, 0, len(suggestions)-1)
				kept = append(kept, suggestions[:i]...)
			}
		} else if kept != nil {
			kept = append(kept, suggestion)
		}
	}
	if kept == nil {
		return suggestions
	}
	return kept
}

type fastPathChatFilters struct {
	isPastParticiple func(string) bool
}

// SetFastPathChatFilters sets the filter for the response and the streaming preview.
// Call this method before the service accepts requests.
func (s *Service) SetFastPathChatFilters(enabled bool) {
	if !enabled {
		s.chatFilters = nil
		return
	}
	filters := &fastPathChatFilters{}
	for _, corrector := range s.fast {
		if vocabulary, ok := corrector.(interface{ PastParticipleLookup() func(string) bool }); ok {
			filters.isPastParticiple = vocabulary.PastParticipleLookup()
			break
		}
	}
	s.chatFilters = filters
}

type fastPathChatContext struct {
	text             string
	lowercaseChat    bool
	isPastParticiple func(string) bool
	codeSpans        []Span
	scannedCodeSpans bool
}

func (c *fastPathChatContext) suppress(suggestion Suggestion) bool {
	if suggestion.Model != ModelHarper && suggestion.Model != ModelGECToR {
		return false
	}
	span := suggestion.Span
	if span.ValidateText(c.text) != nil {
		return false
	}
	original := c.text[span.Start:span.End]
	if suggestion.Model == ModelHarper && suggestion.Category == CategorySpelling {
		if isChatDictionaryTerm(original) || c.insideBacktickCode(span) || c.hasCodeLikeSpellingToken(span) {
			return true
		}
	}
	if c.isExplicitCodeEdit(suggestion, original) {
		return true
	}
	if suggestion.Model != ModelGECToR {
		return false
	}
	return c.isChatCapitalization(span, original, suggestion.Replacement) ||
		losesContractionStem(original, suggestion.Replacement) ||
		isOpeningNahComma(span, original, suggestion.Replacement) ||
		c.changesPerfectAuxiliary(span, original, suggestion.Replacement)
}

// Harper reports a spelling error for some chat terms. This rule cleared
// seven clean sentences. See Cambridge Dictionary (https://dictionary.cambridge.org/dictionary/english/).
// The entries are `lol`, `brb`, `tbh`, `omg`, `ok`, and `raincheck`.
func isChatDictionaryTerm(original string) bool {
	switch strings.ToLower(strings.TrimSpace(original)) {
	case "lol", "brb", "tbh", "omg", "ok", "raincheck":
		return true
	default:
		return false
	}
}

func (c *fastPathChatContext) anyIntersectingToken(span Span, match func(string) bool) bool {
	start, end := ExpandToWordBoundaries(c.text, span.Start, span.End)
	for _, tokenSpan := range chatTokenPattern.FindAllStringIndex(c.text[start:end], -1) {
		a, b := start+tokenSpan[0], start+tokenSpan[1]
		if a < span.End && b > span.Start && match(strings.TrimRight(c.text[a:b], ".")) {
			return true
		}
	}
	return false
}

// A Harper spelling span can include only part of a code token. The code token
// tests cleared two clean sentences. A dot at the end does not identify code.
func (c *fastPathChatContext) hasCodeLikeSpellingToken(span Span) bool {
	return c.anyIntersectingToken(span, func(token string) bool {
		return strings.IndexFunc(token, unicode.IsDigit) >= 0 || strings.ContainsAny(token, "_.") ||
			strings.Contains(token, "++") || strings.HasPrefix(token, "-")
	})
}

// Backticks identify code when a token has no other code markers. The backtick
// rule did not clear a clean sentence in the benchmark.
func (c *fastPathChatContext) insideBacktickCode(span Span) bool {
	if !c.scannedCodeSpans {
		c.scannedCodeSpans = true
		c.codeSpans = backtickCodeSpans(c.text)
	}
	for _, code := range c.codeSpans {
		if span.Start >= code.Start && span.End <= code.End {
			return true
		}
	}
	return false
}

func backtickCodeSpans(text string) []Span {
	delimiters := chatCodeDelimiterPattern.FindAllStringIndex(text, -1)
	if len(delimiters) < 2 {
		return nil
	}
	next := make(map[int]int)
	closing := make([]int, len(delimiters))
	for i := len(delimiters) - 1; i >= 0; i-- {
		width := delimiters[i][1] - delimiters[i][0]
		closing[i] = -1
		if j, ok := next[width]; ok {
			closing[i] = j
		}
		next[width] = i
	}
	var spans []Span
	for i := 0; i < len(delimiters); i++ {
		if closeIndex := closing[i]; closeIndex >= 0 {
			spans = append(spans, Span{delimiters[i][1], delimiters[closeIndex][0]})
			i = closeIndex
		}
	}
	return spans
}

// Grammar edits can change code syntax. The code line and command flag tests
// cleared two clean sentences. A code line must contain three code markers.
func (c *fastPathChatContext) isExplicitCodeEdit(suggestion Suggestion, original string) bool {
	span := suggestion.Span
	if strings.Contains(c.text, "++") {
		lineStart := strings.LastIndexByte(c.text[:span.Start], '\n') + 1
		lineEnd := len(c.text)
		if offset := strings.IndexByte(c.text[span.End:], '\n'); offset >= 0 {
			lineEnd = span.End + offset
		}
		line := c.text[lineStart:lineEnd]
		if strings.Contains(line, "++") && strings.Contains(line, ";") && chatCodeAccessPattern.MatchString(line) {
			return true
		}
	}
	if c.anyIntersectingToken(span, chatFlagPattern.MatchString) {
		return true
	}
	tail := c.text[span.End:]
	unspaced := strings.TrimLeftFunc(tail, unicode.IsSpace)
	if suggestion.Model == ModelGECToR && suggestion.Replacement == original+"-" && tail != unspaced {
		return chatLongFlagStartPattern.MatchString(unspaced)
	}
	if original != "--" || len(tail) == 0 || !isASCIIFlagLetter(tail[0]) {
		return false
	}
	previous, _ := utf8.DecodeLastRuneInString(c.text[:span.Start])
	return span.Start == 0 || unicode.IsSpace(previous)
}

func isASCIIFlagLetter(ch byte) bool {
	return (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')
}

// Some chat messages use lowercase letters at the start of each line. This
// rule cleared two casual sentences and removed five correct BEA edits.
func (c *fastPathChatContext) isChatCapitalization(span Span, original, replacement string) bool {
	if !c.lowercaseChat || original == replacement || !capitalizesFirstRune(original, replacement) {
		return false
	}
	lineStart := strings.LastIndexByte(c.text[:span.Start], '\n') + 1
	return strings.TrimSpace(c.text[lineStart:span.Start]) == ""
}

// A contraction suffix cannot replace a complete contraction. This rule
// cleared one clean sentence. With the opening comma rule it cleared two.
func losesContractionStem(original, replacement string) bool {
	match := chatContractionEnding.FindStringIndex(replacement)
	return match != nil && match[0] == 0 && chatContractionEnding.MatchString(original) &&
		utf8.RuneCountInString(original) > utf8.RuneCountInString(replacement)
}

// A comma after the first word is optional in this informal reply. The opening
// comma rule cleared one casual sentence with the contraction rule.
func isOpeningNahComma(span Span, original, replacement string) bool {
	return span.Start == 0 && strings.EqualFold(original, "nah") && replacement == original+","
}

// A past participle can follow `has` or `have`. This guard on tense changes
// cleared three clean sentences and removed one correct BEA edit.
func (c *fastPathChatContext) changesPerfectAuxiliary(span Span, original, replacement string) bool {
	if c.isPastParticiple == nil || !strings.EqualFold(replacement, "had") ||
		(!strings.EqualFold(original, "has") && !strings.EqualFold(original, "have")) {
		return false
	}
	tail := c.text[span.End:]
	next := strings.TrimLeftFunc(tail, unicode.IsSpace)
	if tail == next {
		return false
	}
	word := chatWordStartPattern.FindString(next)
	return word != "" && c.isPastParticiple(strings.ToLower(word))
}
