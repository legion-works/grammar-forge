package gector

// This file (contractions.go) holds the text math behind
// GF_GECTOR_SPLIT_CONTRACTIONS. It has no cgo/ORT dependency.

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/grammarforge/bridge/internal/correction"
)

const curlyApostrophe = "\u2019"

// contraction is one word such as "didn't". The model sees it as two words,
// "did n't", because its training text has that form.
type contraction struct {
	start, hostEnd, end int    // byte offsets in the original text
	splitStart          int    // byte offset of the host in the split text
	host, suffix        string // as the model sees them: "did", "n't"
	apostrophe          string // as the user wrote it: ' or ’
}

func (c contraction) splitHostEnd() int { return c.splitStart + len(c.host) }

func (c contraction) splitEnd() int { return c.splitHostEnd() + 1 + len(c.suffix) }

// negatedHosts are the words that can be before n't. The value is the spelling
// in that position.
var negatedHosts = map[string]string{
	"ai": "ai", "are": "are", "ca": "ca", "can": "ca", "could": "could", "dare": "dare",
	"did": "did", "do": "do", "does": "does", "had": "had", "has": "has", "have": "have",
	"is": "is", "might": "might", "must": "must", "need": "need", "ought": "ought",
	"sha": "sha", "shall": "sha", "should": "should", "was": "was", "were": "were",
	"will": "wo", "wo": "wo", "would": "would",
}

// possessiveDeterminers cannot be before a contraction suffix.
var possessiveDeterminers = map[string]bool{
	"my": true, "your": true, "his": true, "its": true, "our": true, "their": true,
}

var contractionSuffixes = map[string]bool{"s": true, "m": true, "re": true, "ve": true, "ll": true, "d": true}

// findContractions finds the words that the model must see as two words. It
// ignores a word with more than one apostrophe ("couldn't've") and an
// identifier ("user's_id").
func findContractions(text string) []contraction {
	var found []contraction
	added := 0 // bytes of the split text minus bytes of the original text
	for i := 0; i < len(text); {
		apostrophe := ""
		switch {
		case text[i] == '\'':
			apostrophe = "'"
		case strings.HasPrefix(text[i:], curlyApostrophe):
			apostrophe = curlyApostrophe
		default:
			i++
			continue
		}
		after := i + len(apostrophe)
		start := wordStart(text, i)
		end := wordEnd(text, after)
		at := i
		i = after
		if start == at || end == after || joinsWord(text, start, end) {
			continue
		}
		hostEnd := at
		letters := strings.ToLower(text[after:end])
		if letters == "t" {
			hostEnd = at - 1
			if last := text[hostEnd]; hostEnd == start || last != 'n' && last != 'N' {
				continue
			}
		} else if !contractionSuffixes[letters] {
			continue
		}
		c := contraction{
			start: start, hostEnd: hostEnd, end: end,
			splitStart: start + added,
			host:       text[start:hostEnd],
			suffix:     text[hostEnd:at] + "'" + text[after:end],
			apostrophe: apostrophe,
		}
		added += c.splitEnd() - c.splitStart - (end - start)
		found = append(found, c)
	}
	return found
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

func wordStart(text string, end int) int {
	for end > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:end])
		if !isWordRune(r) {
			break
		}
		end -= size
	}
	return end
}

func wordEnd(text string, start int) int {
	for start < len(text) {
		r, size := utf8.DecodeRuneInString(text[start:])
		if !isWordRune(r) {
			break
		}
		start += size
	}
	return start
}

// joinsWord reports whether text[start:end] is only a part of a longer word: a
// different apostrophe or an underscore connects it to a letter or a number.
func joinsWord(text string, start, end int) bool {
	before, rest := text[:start], text[end:]
	for _, a := range []string{"'", curlyApostrophe, "_"} {
		if b, ok := strings.CutSuffix(before, a); ok && wordStart(b, len(b)) < len(b) {
			return true
		}
		if r, ok := strings.CutPrefix(rest, a); ok && wordEnd(r, 0) > 0 {
			return true
		}
	}
	return false
}

// splitContractions gives the text for the model and a translator that maps a
// byte span in that text to the original text (see applyAndTrack).
func splitContractions(text string, found []contraction) (string, func(start, end int) (int, int, bool)) {
	edits := make([]correction.Suggestion, 0, 2*len(found))
	for _, c := range found {
		edits = append(edits, correction.Suggestion{Span: correction.Span{Start: c.hostEnd, End: c.hostEnd}, Replacement: " "})
		if c.apostrophe == curlyApostrophe {
			at := c.hostEnd + strings.IndexByte(c.suffix, '\'')
			edits = append(edits, correction.Suggestion{Span: correction.Span{Start: at, End: at + len(curlyApostrophe)}, Replacement: "'"})
		}
	}
	return applyAndTrack(text, edits)
}

// joinContractions maps suggestions for the split text to the original text.
// The edits of the two parts of a contraction become one edit of the full
// word. It drops an edit that join refuses.
func joinContractions(split string, found []contraction, sugs []correction.Suggestion, back func(start, end int) (int, int, bool)) []correction.Suggestion {
	var out []correction.Suggestion
	parts := make([][2]*correction.Suggestion, len(found))
	for _, s := range sugs {
		i := sort.Search(len(found), func(i int) bool { return s.Span.Start < found[i].splitEnd() })
		if i == len(found) || s.Span.End <= found[i].splitStart {
			if start, end, ok := back(s.Span.Start, s.Span.End); ok {
				s.Span = correction.Span{Start: start, End: end}
				out = append(out, s)
			}
			continue
		}
		c, start, end := found[i], s.Span.Start, s.Span.End
		if split[start] == ' ' { // a deletion includes the space before the word
			start++
		} else if split[end-1] == ' ' { // or the space after it
			end--
		}
		switch {
		case start == c.splitStart && end == c.splitHostEnd():
			parts[i][0] = &s
		case start == c.splitHostEnd()+1 && end == c.splitEnd():
			parts[i][1] = &s
		}
	}
	for i, c := range found {
		if s, ok := c.join(parts[i][0], parts[i][1]); ok {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Span.Start < out[j].Span.Start })
	return out
}

// join makes one edit of the full word from the edits of its two parts.
func (c contraction) join(hostEdit, suffixEdit *correction.Suggestion) (correction.Suggestion, bool) {
	host, suffix, added := c.host, c.suffix, ""
	if hostEdit != nil && hostEdit.RuleID == "GECTOR_APPEND" { // no word goes between the two parts
		hostEdit = nil
	}
	if suffixEdit != nil && suffixEdit.RuleID == "GECTOR_APPEND" {
		added = strings.TrimPrefix(suffixEdit.Replacement, c.suffix)
		if strings.HasPrefix(added, "'") || strings.EqualFold(added, "n't") { // "don'tn't"
			added, suffixEdit = "", nil
		}
	} else if suffixEdit != nil {
		suffix = suffixEdit.Replacement
	}
	if hostEdit != nil {
		host = hostEdit.Replacement
		if possessiveDeterminers[strings.ToLower(host)] && !c.negation() {
			// "they" → "their" in "they're keys": the suffix cannot stay.
			suffix, suffixEdit, added = "", nil, ""
		}
	}
	var edit correction.Suggestion
	switch {
	case hostEdit != nil && suffixEdit != nil:
		edit = *hostEdit
		edit.Confidence = min(edit.Confidence, suffixEdit.Confidence)
	case hostEdit != nil:
		edit = *hostEdit
	case suffixEdit != nil:
		edit = *suffixEdit
	default:
		return correction.Suggestion{}, false
	}
	word, ok := c.joinParts(host, suffix)
	if ok && (isCaseEdit(hostEdit) || isCaseEdit(suffixEdit)) {
		ok = hasUniformCase(word) // "DON'T" → "DOn't"
	} else {
		word = c.matchCase(word)
	}
	if !ok || word+added == c.host+c.suffix {
		return correction.Suggestion{}, false
	}
	edit.Span = correction.Span{Start: c.start, End: c.end}
	edit.Replacement = strings.Replace(word, "'", c.apostrophe, 1) + added
	return edit, true
}

func (c contraction) negation() bool { return strings.EqualFold(c.suffix, "n't") }

// joinParts writes the two parts as the user must see them. It reports false
// if they make no correct word or if the edit reverses the meaning.
func (c contraction) joinParts(host, suffix string) (string, bool) {
	if host == c.host && suffix == c.suffix {
		return host + suffix, true
	}
	lower := strings.ToLower(host)
	switch strings.ToLower(suffix) {
	case "n't":
		form, ok := negatedHosts[lower]
		if ok && form != lower { // "can" → "ca", "will" → "wo"
			host = form
		}
		return host + suffix, ok && c.negation()
	case "'d":
		if !strings.EqualFold(c.suffix, suffix) {
			return "", false // "he's" → "he'd" only changes the tense
		}
	case "'":
		if !strings.HasSuffix(lower, "s") {
			return "", false // "teenager's" → "teenager'"
		}
	case "'m":
		if lower != "i" {
			return "", false
		}
	case "'re":
		if lower == "i" || lower == "he" || lower == "she" || lower == "it" {
			return "", false
		}
	case "'ve":
		if lower == "he" || lower == "she" || lower == "it" {
			return "", false
		}
	}
	switch {
	case c.negation():
		return "", false // "didn't" → "did"
	case strings.HasPrefix(suffix, "'"):
		return host + suffix, host != ""
	case host == "" || suffix == "":
		return host + suffix, host+suffix != ""
	default:
		return host + " " + suffix, true
	}
}

// matchCase gives word the capitals of the input word, because the words of the
// model are lowercase. The capital of "I" does not come from its position.
func (c contraction) matchCase(word string) string {
	switch input := c.host + c.suffix; {
	case input == strings.ToUpper(input):
		return strings.ToUpper(word)
	case c.host != "I" && isCapitalized(input):
		return capitalize(word)
	default:
		return word
	}
}

func isCaseEdit(edit *correction.Suggestion) bool {
	return edit != nil && strings.HasPrefix(edit.RuleID, "GECTOR_TRANSFORM_CASE_")
}

func hasUniformCase(word string) bool {
	lower := strings.ToLower(word)
	return word == lower || word == strings.ToUpper(word) || word == capitalize(lower)
}

func isCapitalized(word string) bool {
	return word == capitalize(word) && word != strings.ToLower(word)
}

func capitalize(word string) string {
	_, size := utf8.DecodeRuneInString(word)
	return strings.ToUpper(word[:size]) + word[size:]
}
