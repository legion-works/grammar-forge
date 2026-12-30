package correction

import (
	"regexp"
	"slices"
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
	chatDoubleCapitalPattern = regexp.MustCompile(`^\p{Lu}{2}\p{Ll}+$`)
	chatFirstPersonPattern   = regexp.MustCompile(`\bI\b`)
	chatEmphasisWordPattern  = regexp.MustCompile(`^_{1,2}[\pL][\pL\pM]*_{1,2}$`)
	chatMarkupRunPattern     = regexp.MustCompile(`\*+|_+|~+|\|+`)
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

// SetHarperChatDisabledRules hides the suggestions of these Harper rules in chat messages. The chat filters must be on.
func (s *Service) SetHarperChatDisabledRules(rules []string) { s.chatDisabledRules = rules }

// SetFastPathChatSkipCapitals hides each suggestion in a chat message that only changes the letter case.
// The chat filters must be on.
func (s *Service) SetFastPathChatSkipCapitals(enabled bool) { s.skipChatCapitals = enabled }

func (s *Service) newFastPathChatContext(req Request) *fastPathChatContext {
	c := newFastPathChatContext(req.Text)
	if isChatSource(req.Source) {
		c.disabledRules, c.skipCapitals = s.chatDisabledRules, s.skipChatCapitals
	}
	return c
}

func (c *fastPathChatContext) filter(suggestions []Suggestion) []Suggestion {
	for _, suggestion := range suggestions {
		if c.isDisabledRule(suggestion) || c.isHiddenCapitals(suggestion) {
			places := c.capitalChanges(suggestion)
			c.hiddenCapitals = append(c.hiddenCapitals, places...)
			if len(places) > 0 && capitalizesName(suggestion) {
				c.knownNames = append(c.knownNames, suggestion.Span)
			}
		}
	}
	return filterSuggestions(suggestions, func(suggestion Suggestion) bool {
		return c.isDisabledRule(suggestion) || c.isHiddenCapitals(suggestion) || c.repeatsHiddenCapitals(suggestion) || c.isKnownName(suggestion) || c.suppress(suggestion)
	})
}

func (c *fastPathChatContext) isDisabledRule(suggestion Suggestion) bool {
	if suggestion.Model != ModelHarper || len(c.disabledRules) == 0 || suggestion.Span.ValidateText(c.text) != nil {
		return false
	}
	original := c.text[suggestion.Span.Start:suggestion.Span.End]
	// For some names, Harper gives the correct capital letters as a spelling edit, such as "zigbee" to "Zigbee".
	return (slices.Contains(c.disabledRules, suggestion.RuleID) ||
		(suggestion.RuleID == "SpellCheck" && slices.Contains(c.disabledRules, "OrthographicConsistency") &&
			strings.EqualFold(original, suggestion.Replacement))) &&
		!repairsDoubleCapital(original, suggestion.Replacement)
}

// isHiddenCapitals finds an edit that only changes the letter case. It reads the edit, not the name of the rule, thus
// it also finds the edits of a new Harper rule.
func (c *fastPathChatContext) isHiddenCapitals(suggestion Suggestion) bool {
	if !c.skipCapitals || (suggestion.Model != ModelHarper && suggestion.Model != ModelGECToR) || suggestion.Span.ValidateText(c.text) != nil {
		return false
	}
	return len(c.capitalChanges(suggestion)) > 0 &&
		!repairsDoubleCapital(c.text[suggestion.Span.Start:suggestion.Span.End], suggestion.Replacement)
}

// capitalizesName is false for the rules that also change words that are not names, and for GECToR, which has no
// list of names.
func capitalizesName(suggestion Suggestion) bool {
	return suggestion.Model == ModelHarper && suggestion.RuleID != "SentenceCapitalization" && suggestion.RuleID != "UseTitleCase"
}

// isKnownName finds a spelling edit on a name that only has different capital letters. Harper gives two edits for
// "york": "York" and "you". Without the first one, the user would see the second one. An edit for a typing slip stays,
// because many short typing errors are also names: "aws" for "was", "rom" for "from".
func (c *fastPathChatContext) isKnownName(suggestion Suggestion) bool {
	if suggestion.Model != ModelHarper || suggestion.RuleID != "SpellCheck" ||
		!slices.ContainsFunc(c.knownNames, func(span Span) bool {
			return span.Start <= suggestion.Span.Start && suggestion.Span.End <= span.End
		}) {
		return false
	}
	original := c.text[suggestion.Span.Start:suggestion.Span.End]
	return !repairsDoubleCapital(original, suggestion.Replacement) && !repairsSpellingSlip(original, suggestion.Replacement)
}

func repairsSpellingSlip(original, replacement string) bool {
	word, fix := strings.ToLower(original), strings.ToLower(replacement)
	return isShortASCIISpellingWord(word) && isShortASCIISpellingWord(fix) && (isSpellingSlip(word, fix) || isNeighbourKeySlip(word, fix))
}

// repairsDoubleCapital finds a typing error such as "THis" for "This" or "this". It is not a style.
func repairsDoubleCapital(original, replacement string) bool {
	_, size := utf8.DecodeRuneInString(original)
	return chatDoubleCapitalPattern.MatchString(original) &&
		(replacement == original[:size]+strings.ToLower(original[size:]) || replacement == strings.ToLower(original))
}

// repeatsHiddenCapitals finds a GECToR edit that replaces a hidden Harper edit with the same change of letter case.
// The preview filters the two engines one after the other, thus the places stay in the context.
func (c *fastPathChatContext) repeatsHiddenCapitals(suggestion Suggestion) bool {
	if suggestion.Model != ModelGECToR || len(c.hiddenCapitals) == 0 || suggestion.Span.ValidateText(c.text) != nil ||
		repairsDoubleCapital(c.text[suggestion.Span.Start:suggestion.Span.End], suggestion.Replacement) {
		return false
	}
	places := c.capitalChanges(suggestion)
	return len(places) > 0 && !slices.ContainsFunc(places, func(place int) bool { return !slices.Contains(c.hiddenCapitals, place) })
}

// capitalChanges gives the places in the text where an edit changes the letter case. It gives no places if the edit
// also changes the letters.
func (c *fastPathChatContext) capitalChanges(suggestion Suggestion) []int {
	original := c.text[suggestion.Span.Start:suggestion.Span.End]
	if !strings.EqualFold(original, suggestion.Replacement) {
		return nil
	}
	var places []int
	letters, i := []rune(suggestion.Replacement), 0
	for offset, letter := range original {
		if letters[i] != letter {
			places = append(places, suggestion.Span.Start+offset)
		}
		i++
	}
	return places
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
	disabledRules    []string
	skipCapitals     bool
	hiddenCapitals   []int  // places where a hidden suggestion changes the letter case
	knownNames       []Span // words that a hidden suggestion only gives other capital letters
	text             string
	lowercaseChat    bool
	lowercaseStart   bool
	scannedStarts    bool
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
	if changesOnlyFormatCharacters(original, suggestion.Replacement) || changesChatMarkup(c.text, span, suggestion.Replacement) {
		return true
	}
	if c.isChatCapitalization(span, original, suggestion.Replacement) {
		return true
	}
	if c.isEmojiCode(span) || c.insideBacktickCode(span) || c.isExplicitCodeLine(span) || c.isCommandFlag(span) || c.joinsLongFlag(suggestion, original) {
		return true
	}
	if suggestion.Model == ModelHarper {
		return isChatDictionaryTerm(original) ||
			(suggestion.Category == CategorySpelling && c.hasCodeIdentifier(span) &&
				(!c.isShouted(span) || changesOnlyCapitals(original, suggestion)))
	}
	if suggestion.Model != ModelGECToR {
		return false
	}
	// An edit that includes a backtick can change which text is code.
	return strings.Contains(original+suggestion.Replacement, "`") ||
		c.removesUnderscoreEmphasis(span, suggestion.Replacement) ||
		losesContractionStem(original, suggestion.Replacement) ||
		c.isOptionalChatOpenerComma(span, original, suggestion.Replacement)
}

func changesOnlyFormatCharacters(original, replacement string) bool {
	return original != replacement && strings.Map(withoutFormatCharacter, original) == strings.Map(withoutFormatCharacter, replacement)
}

func withoutFormatCharacter(r rune) rune {
	if unicode.Is(unicode.Cf, r) {
		return -1
	}
	return r
}

// The word tokenizer splits off some Markdown markers. Use byte spans to find them.
func changesChatMarkup(text string, span Span, replacement string) bool {
	if !strings.ContainsAny(text[span.Start:span.End], "*_~|") && !strings.ContainsAny(replacement, "*_~|") {
		return false
	}
	before := chatMarkupAtEdit(text, span)
	if len(before) == 0 {
		return false
	}
	edited := text[:span.Start] + replacement + text[span.End:]
	after := chatMarkupAtEdit(edited, Span{span.Start, span.Start + len(replacement)})
	return !slices.Equal(before, after)
}

// Include markers at the ends of the edit because an insertion can change their width.
func chatMarkupAtEdit(text string, span Span) []string {
	runs := chatMarkupRunPattern.FindAllStringIndex(text, -1)
	if len(runs) < 2 {
		return nil
	}
	codeSpans := backtickCodeSpans(text)
	opened := make(map[string][]int)
	paired := make([]bool, len(runs))
	for i, run := range runs {
		start, end := run[0], run[1]
		for len(codeSpans) != 0 && codeSpans[0].End <= start {
			codeSpans = codeSpans[1:]
		}
		if len(codeSpans) != 0 && start >= codeSpans[0].Start {
			continue
		}
		marker := text[start:end]
		switch marker {
		case "*", "**", "***", "_", "__", "~~", "||":
		default:
			continue
		}
		if chatMarkupEscaped(text, start) {
			continue
		}
		canOpen, canClose := chatMarkupFlanking(text, start, end)
		stack := opened[marker]
		if canClose && len(stack) != 0 {
			paired[stack[len(stack)-1]], paired[i] = true, true
			opened[marker] = stack[:len(stack)-1]
		} else if canOpen {
			opened[marker] = append(stack, i)
		}
	}
	var markers []string
	for i, run := range runs {
		if paired[i] && span.Start <= run[1] && run[0] <= span.End {
			markers = append(markers, text[run[0]:run[1]])
		}
	}
	return markers
}

func chatMarkupEscaped(text string, start int) bool {
	before := start
	for before > 0 && text[before-1] == '\\' {
		before--
	}
	return (start-before)%2 != 0
}

// An underscore between letters can be part of an identifier, not a marker.
func chatMarkupFlanking(text string, start, end int) (bool, bool) {
	left, _ := utf8.DecodeLastRuneInString(text[:start])
	right, _ := utf8.DecodeRuneInString(text[end:])
	leftSpace := start == 0 || unicode.IsSpace(left)
	rightSpace := end == len(text) || unicode.IsSpace(right)
	leftPunctuation := unicode.IsPunct(left) || unicode.IsSymbol(left)
	rightPunctuation := unicode.IsPunct(right) || unicode.IsSymbol(right)
	canOpen := !rightSpace && (!rightPunctuation || leftSpace || leftPunctuation)
	canClose := !leftSpace && (!leftPunctuation || rightSpace || rightPunctuation)
	if text[start] == '_' {
		return canOpen && (!canClose || leftPunctuation), canClose && (!canOpen || rightPunctuation)
	}
	return canOpen, canClose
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

// One word in capital letters is usually an abbreviation. But if the words on its two sides are also in capital
// letters, the user shouts, and the word is prose. At the end of a line, the two nearest words decide.
// A word of less than four letters stays an abbreviation, such as "PTY".
func (c *fastPathChatContext) isShouted(span Span) bool {
	word := c.text[span.Start:span.End]
	if len(word) < 4 || !isCapitals(word) || !c.anyIntersectingToken(span, func(_ int, token string) bool { return token == word }) {
		return false
	}
	return shouts(nearestLineWords(c.text[:span.Start], true), nearestLineWords(c.text[span.End:], false))
}

// changesOnlyCapitals finds a word that Harper knows with other capital letters, such as "LEDs" for "LEDS".
func changesOnlyCapitals(original string, suggestion Suggestion) bool {
	return strings.EqualFold(original, suggestion.Replacement) ||
		slices.ContainsFunc(suggestion.Replacements, func(fix string) bool { return strings.EqualFold(original, fix) })
}

// nearestLineWords gives a maximum of two words with two or more letters, the nearest word first. It reads only
// as far as necessary, because a line can be very long.
func nearestLineWords(text string, backward bool) []string {
	decode, trim := utf8.DecodeRuneInString, strings.TrimLeftFunc
	if backward {
		decode, trim = utf8.DecodeLastRuneInString, strings.TrimRightFunc
	}
	cut := func(size int) (part, rest string) {
		if backward {
			return text[len(text)-size:], text[:len(text)-size]
		}
		return text[:size], text[size:]
	}
	var words []string
	for text != "" && len(words) < 2 {
		r, size := decode(text)
		if r == '\n' {
			break
		}
		if unicode.IsLetter(r) {
			size = len(text) - len(trim(text, func(r rune) bool {
				return unicode.IsLetter(r) || r == '\'' || r == '’'
			}))
		}
		var part string
		part, text = cut(size)
		if utf8.RuneCountInString(lettersAndDigits(part)) > 1 {
			words = append(words, part)
		}
	}
	return words
}

// shouts reads the nearest word of each side, or two words of one side if the other side has none.
func shouts(before, after []string) bool {
	nearest := slices.Concat(before[:min(1, len(before))], after[:min(1, len(after))])
	if len(nearest) == 1 {
		nearest = slices.Concat(before[:min(2, len(before))], after[:min(2, len(after))])
	}
	return len(nearest) == 2 && strings.ToUpper(nearest[0]) == nearest[0] && strings.ToUpper(nearest[1]) == nearest[1]
}

// isEmojiCode finds an edit in an emoji code such as ":sweat_smile:". While the user types the code, the last colon
// is absent. A colon directly before a word is an emoji code only if no letter or digit is before the colon.
func (c *fastPathChatContext) isEmojiCode(span Span) bool {
	inName := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_+-", r)
	}
	start := len(strings.TrimRightFunc(c.text[:span.Start], inName))
	if !strings.HasPrefix(c.text[start:], ":") {
		if !strings.HasSuffix(c.text[:start], ":") {
			return false
		}
		start--
	}
	end := len(c.text) - len(strings.TrimLeftFunc(c.text[start+1:], inName))
	if strings.HasPrefix(c.text[end:], ":") {
		end++
	}
	before, _ := utf8.DecodeLastRuneInString(c.text[:start])
	first, _ := utf8.DecodeRuneInString(c.text[start+1:])
	// The deletion of the word after the code includes the space, thus it starts at the end of the code.
	return span.Start < end && unicode.IsLetter(first) && !unicode.IsLetter(before) && !unicode.IsDigit(before)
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

// Some users do not start sentences with a capital letter in chat messages.
func (c *fastPathChatContext) isChatCapitalization(span Span, original, replacement string) bool {
	if !strings.EqualFold(original, replacement) || strings.IndexFunc(replacement, chatUppercase) < 0 {
		return false
	}
	return c.lowercaseChat || (startsChatSentence(c.text, span.Start) && c.startsSentencesInLowercase())
}

func (c *fastPathChatContext) startsSentencesInLowercase() bool {
	if !c.scannedStarts {
		c.lowercaseStart = startsSentencesInLowercase(c.text)
		c.scannedStarts = true
	}
	return c.lowercaseStart
}

// startsSentencesInLowercase reports a chat message that has capital letters
// only in names. A full stop at the end shows edited text, so it needs the
// capital letter. A question mark does not show that.
func startsSentencesInLowercase(text string) bool {
	if tail := strings.TrimRightFunc(text, unicode.IsSpace); !strings.HasSuffix(tail, "?") && chatHasTerminalPunctuation(tail) {
		return false
	}
	// This is startsChatSentence for all letters in one scan.
	afterBoundary, letterInLine := true, false
	for _, r := range text {
		switch {
		case unicode.IsLetter(r):
			if chatUppercase(r) && (afterBoundary || !letterInLine) {
				return false
			}
			afterBoundary, letterInLine = false, true
		case r == '\n':
			afterBoundary, letterInLine = true, false
		case r == '\r' || r == '.' || r == '!' || r == '?':
			afterBoundary = true
		case r != ' ' && r != '\t':
			afterBoundary = false
		}
	}
	return true
}

// A list mark can be before the first word of a line.
func startsChatSentence(text string, pos int) bool {
	if isTrueSentenceStart(text, pos) {
		return true
	}
	last := strings.LastIndexFunc(text[:pos], func(r rune) bool { return r == '\n' || unicode.IsLetter(r) })
	return last < 0 || text[last] == '\n'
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
