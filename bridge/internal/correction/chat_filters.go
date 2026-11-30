package correction

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	chatTokenPattern         = regexp.MustCompile(`-{1,2}[\pL\pM\pN_][\pL\pM\pN_.+\-]*|[\pL\pM\pN_][\pL\pM\pN_.+\-]*`)
	chatFlagPattern          = regexp.MustCompile(`^-{1,2}[A-Za-z][A-Za-z0-9_\-]*$`)
	chatIdentifierPattern    = regexp.MustCompile(`^[a-z][a-z0-9]*(?:[_.][a-z][a-z0-9]*)+$|^[A-Z][A-Z0-9]*(?:_[A-Z][A-Z0-9]*)+$|^[a-z][a-z0-9]*(?:[A-Z][a-z0-9]+)+$|^[A-Z]{2,}(?:-[0-9]+)?$`)
	chatLongFlagPattern      = regexp.MustCompile(`^--[A-Za-z][A-Za-z0-9]*(?:-[A-Za-z0-9]+)*$`)
	chatCodeStatementPattern = regexp.MustCompile(`^[\t ]*(?:[A-Za-z_]\w*[\t ]*(?:\+\+|--)[\t ]*;|(?:const|let|var|return)[\t ]+)`)
	chatFirstPersonPattern   = regexp.MustCompile(`\bI\b`)
	chatEmphasisWordPattern  = regexp.MustCompile(`^_{1,2}[\pL][\pL\pM]*_{1,2}$`)
	chatCodeDelimiterPattern = regexp.MustCompile("`+")
	chatContractionEnding    = regexp.MustCompile(`(?i)(?:n['’]t|['’](?:m|s|d|ve|re|ll))$`)
)

func newFastPathChatContext(text string) *fastPathChatContext {
	return &fastPathChatContext{
		text:          text,
		lowercaseChat: !chatHasTerminalPunctuation(text) && strings.IndexFunc(text, chatUppercase) < 0,
	}
}

func chatHasTerminalPunctuation(text string) bool {
	tail := strings.TrimRightFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.Is(unicode.Pf, r) || unicode.Is(unicode.Pe, r) || r == '"' || r == '\''
	})
	last, _ := utf8.DecodeLastRuneInString(tail)
	return unicode.Is(unicode.Sentence_Terminal, last) || last == '…'
}

func chatUppercase(r rune) bool { return unicode.IsUpper(r) || unicode.IsTitle(r) }

func (c *fastPathChatContext) filter(suggestions []Suggestion) []Suggestion {
	return filterSuggestions(suggestions, c.suppress)
}

func filterSuggestions(suggestions []Suggestion, drop func(Suggestion) bool) []Suggestion {
	var kept []Suggestion
	for i, suggestion := range suggestions {
		if drop(suggestion) {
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

// SetFastPathChatFilters sets the filter for the response and the streaming preview.
// Call this method before the service accepts requests.
func (s *Service) SetFastPathChatFilters(enabled bool) {
	s.chatFilters = enabled
}

type fastPathChatContext struct {
	text             string
	lowercaseChat    bool
	codeSpans        []Span
	scannedCodeSpans bool
	codeLines        map[int]bool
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
	if c.isChatCapitalization(original, suggestion.Replacement) {
		return true
	}
	if c.insideBacktickCode(span) || c.isExplicitCodeLine(span) || c.isCommandFlag(span) || c.joinsLongFlag(suggestion, original) {
		return true
	}
	if suggestion.Model == ModelHarper {
		return isChatDictionaryTerm(original) || (suggestion.Category == CategorySpelling && c.hasCodeIdentifier(span))
	}
	if suggestion.Model != ModelGECToR {
		return false
	}
	return c.removesUnderscoreEmphasis(span, suggestion.Replacement) ||
		losesContractionStem(original, suggestion.Replacement) ||
		c.isOptionalChatOpenerComma(span, original, suggestion.Replacement)
}

// Keep the Markdown markers when a suggestion changes an emphasized word.
func (c *fastPathChatContext) removesUnderscoreEmphasis(span Span, replacement string) bool {
	return c.anyIntersectingToken(span, func(start int, token string) bool {
		if !chatEmphasisWordPattern.MatchString(token) {
			return false
		}
		leading := len(token) - len(strings.TrimLeft(token, "_"))
		trailing := len(token) - len(strings.TrimRight(token, "_"))
		if leading != trailing {
			return false
		}
		end := start + len(token)
		removed := max(0, min(span.End, start+leading)-max(span.Start, start)) +
			max(0, min(span.End, end)-max(span.Start, end-trailing))
		return strings.Count(replacement, "_") < removed
	})
}

// Harper can report a spelling error for informal words. See Cambridge Dictionary
// (https://dictionary.cambridge.org/dictionary/english/).
// The entries are `lol`, `brb`, `tbh`, `omg`, `ok`, and `raincheck`.
func isChatDictionaryTerm(original string) bool {
	switch strings.ToLower(original) {
	case "lol", "brb", "tbh", "omg", "ok", "raincheck":
		return true
	default:
		return false
	}
}

// Do not classify prose as code only because a code token occurs on the line.
func (c *fastPathChatContext) isExplicitCodeLine(span Span) bool {
	start := strings.LastIndexByte(c.text[:span.Start], '\n') + 1
	if explicit, ok := c.codeLines[start]; ok {
		return explicit
	}
	line, _, _ := strings.Cut(c.text[start:], "\n")
	explicit := false
	if chatCodeStatementPattern.MatchString(line) {
		markers := 0
		for _, marker := range []string{";", "++", "=>"} {
			if strings.Contains(line, marker) {
				markers++
			}
		}
		for _, pair := range []string{"()", "[]", "?:"} {
			if left := strings.IndexByte(line, pair[0]); left >= 0 && strings.IndexByte(line[left+1:], pair[1]) >= 0 {
				markers++
			}
		}
		explicit = markers >= 3
	}
	if c.codeLines == nil {
		c.codeLines = make(map[int]bool)
	}
	c.codeLines[start] = explicit
	return explicit
}

func (c *fastPathChatContext) anyIntersectingToken(span Span, match func(int, string) bool) bool {
	start, end := ExpandToWordBoundaries(c.text, span.Start, span.End)
	for _, tokenSpan := range chatTokenPattern.FindAllStringIndex(c.text[start:end], -1) {
		a, b := start+tokenSpan[0], start+tokenSpan[1]
		if a < span.End && b > span.Start && match(a, strings.TrimRight(c.text[a:b], ".")) {
			return true
		}
	}
	return false
}

// Digits and punctuation can occur in prose. Look for an identifier at the edit.
func (c *fastPathChatContext) hasCodeIdentifier(span Span) bool {
	return c.anyIntersectingToken(span, func(_ int, token string) bool {
		return chatIdentifierPattern.MatchString(token)
	})
}

// Backticks identify code when a token has no other code markers.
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

// A single hyphen can be prose. A short flag must follow a command.
func (c *fastPathChatContext) isCommandFlag(span Span) bool {
	return c.anyIntersectingToken(span, func(start int, token string) bool {
		if chatLongFlagPattern.MatchString(token) {
			return true
		}
		if !chatFlagPattern.MatchString(token) || start == 0 {
			return false
		}
		previous, _ := utf8.DecodeLastRuneInString(c.text[:start])
		if !unicode.IsSpace(previous) {
			return false
		}
		line := c.text[strings.LastIndexByte(c.text[:start], '\n')+1 : start]
		fields := strings.Fields(line)
		if len(fields) == 0 {
			return false
		}
		switch fields[0] {
		case "$", ">":
			return len(fields) > 1
		case "curl", "docker", "git", "go", "kubectl", "npm", "pnpm", "python", "python3", "ssh", "sudo", "uv":
			return true
		default:
			return strings.HasPrefix(fields[0], "./")
		}
	})
}

func (c *fastPathChatContext) joinsLongFlag(suggestion Suggestion, original string) bool {
	if suggestion.Model != ModelGECToR || suggestion.Replacement != original+"-" {
		return false
	}
	tail := c.text[suggestion.Span.End:]
	flag := strings.TrimLeft(tail, " \t")
	if flag == tail {
		return false
	}
	return strings.HasPrefix(flag, "--") && chatLongFlagPattern.MatchString(strings.TrimRight(chatTokenPattern.FindString(flag), "."))
}

// Some users do not use capital letters in chat messages without punctuation.
func (c *fastPathChatContext) isChatCapitalization(original, replacement string) bool {
	return c.lowercaseChat && strings.EqualFold(original, replacement) && strings.IndexFunc(replacement, chatUppercase) >= 0
}

// A contraction suffix cannot replace a complete contraction.
func losesContractionStem(original, replacement string) bool {
	match := chatContractionEnding.FindStringIndex(replacement)
	return match != nil && match[0] == 0 && chatContractionEnding.MatchString(original) &&
		utf8.RuneCountInString(original) > utf8.RuneCountInString(replacement)
}

// In casual chat, the comma after a short reply is optional.
func (c *fastPathChatContext) isOptionalChatOpenerComma(span Span, original, replacement string) bool {
	if span.Start != 0 || replacement != original+"," || chatHasTerminalPunctuation(c.text) {
		return false
	}
	switch original {
	case "nah", "yeah", "yep", "nope":
		tail := c.text[span.End:]
		fields := strings.Fields(tail)
		if len(fields) > 0 && strings.HasSuffix(fields[0], ",") {
			return false
		}
		return strings.IndexFunc(chatFirstPersonPattern.ReplaceAllString(tail, "i"), chatUppercase) < 0
	default:
		return false
	}
}
