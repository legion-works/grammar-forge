package correction

import (
	_ "embed"
	"iter"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// afrikaansWordList has one group of words after each [group] line.
//
//go:embed afrikaans_words.txt
var afrikaansWordList string

const (
	afrikaansWord  = "afrikaans"
	afrikaansWeak  = "weak"
	afrikaansLoan  = "loan"
	afrikaansBoth  = "shared"
	englishGrammar = "english"
)

// These limits let technical terms and rare words stay in an Afrikaans sentence.
// A short English text without a grammar word is usual in chat, thus its limit is lower.
const (
	maxUnknownPerAfrikaansWord      = 3
	maxUnknownPerAfrikaansWordShort = 1
	shortSentenceWords              = 3
)

// afrikaansWordGroups gives the group name of each word in the list.
var afrikaansWordGroups = sync.OnceValue(func() map[string]string {
	groups := make(map[string]string)
	group := ""
	for line := range strings.Lines(afrikaansWordList) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			group = strings.Trim(line, "[]")
		default:
			for _, word := range strings.Fields(line) {
				groups[word] = group
			}
		}
	}
	return groups
})

// SetSkipAfrikaansSentences stops the check of sentences in Afrikaans, in the response and in the preview.
// Call this method before the service accepts requests.
func (s *Service) SetSkipAfrikaansSentences(enabled bool) { s.skipAfrikaans = enabled }

func (s *Service) skipsSentence(sentence string) bool {
	return s.skipAfrikaans && isAfrikaansSentence(sentence)
}

// skippedSentences gives the sentences of text that the service does not check.
// The value all is true if no other sentence is in the text.
func (s *Service) skippedSentences(text string) (skipped []Span, all bool) {
	if !s.skipAfrikaans {
		return nil, false
	}
	sentences := SegmentSentences(text)
	for _, sentence := range sentences {
		if isAfrikaansSentence(text[sentence.Start:sentence.End]) {
			skipped = append(skipped, Span(sentence))
		}
	}
	return skipped, len(skipped) > 0 && len(skipped) == len(sentences)
}

func dropSuggestionsInSentences(suggestions []Suggestion, sentences []Span) []Suggestion {
	if len(sentences) == 0 {
		return suggestions
	}
	return filterSuggestions(suggestions, func(suggestion Suggestion) bool {
		return slices.ContainsFunc(sentences, func(sentence Span) bool {
			return suggestionSpansConflict(suggestion.Span, sentence)
		})
	})
}

// isAfrikaansSentence finds more Afrikaans words than English grammar words, and not too many unknown words.
//
// An error here hides real corrections in an English sentence. Thus words that English text can also have
// are not sufficient: a weak word counts only adjacent to other proof, and a loan word counts only if
// the sentence has no English and no unknown word. A sentence without this proof can still have it in the
// large word list.
func isAfrikaansSentence(sentence string) bool {
	groups := afrikaansWordGroups()
	words, afrikaans, weak, loan, shared, english, unknown := 0, 0, 0, 0, 0, 0, 0
	for word := range sentenceWords(sentence) {
		words++
		group := groups[word.text]
		switch {
		case group == englishGrammar:
			english++
		case group == afrikaansBoth:
			shared++
		case word.name:
			// A name shows no language. "Groot" and "Van" are also in English text.
		case group == afrikaansWord:
			afrikaans++
		case group == afrikaansWeak:
			weak++
		case group == afrikaansLoan:
			loan++
		default:
			unknown++
		}
	}
	if afrikaans == 0 && (weak < 2 || english > 0) {
		if loan > 0 && english == 0 && unknown == 0 {
			return true
		}
	} else {
		limit := maxUnknownPerAfrikaansWord
		if afrikaans+weak+loan+shared+english+unknown <= shortSentenceWords {
			limit = maxUnknownPerAfrikaansWordShort
		}
		if afrikaans+weak > english && unknown <= limit*(afrikaans+weak) {
			return true
		}
	}
	return english == 0 && usesAfrikaansLexicon(sentence, words)
}

type sentenceToken struct {
	text string
	// name is true for a word with a capital letter that is not the first word.
	name bool
}

// sentenceWords gives the words of a sentence without numbers, identifiers, and punctuation.
func sentenceWords(sentence string) iter.Seq[sentenceToken] {
	return func(yield func(sentenceToken) bool) {
		first := true
		for token := range strings.FieldsSeq(sentence) {
			word, capital := sentenceWord(token)
			if word == "" {
				continue
			}
			name := capital && !first
			first = false
			if isPlainWord(word) && !yield(sentenceToken{text: word, name: name}) {
				return
			}
		}
	}
}

// sentenceWord removes the punctuation around a word and changes it to lower case with ASCII apostrophes.
func sentenceWord(token string) (word string, capital bool) {
	token = strings.TrimFunc(token, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && !isApostrophe(r)
	})
	word = strings.TrimFunc(token, isApostrophe)
	if strings.EqualFold(word, "n") && len(token) > len(word) && !strings.HasPrefix(token, word) {
		return "'n", false // the indefinite article
	}
	initial, _ := utf8.DecodeRuneInString(word)
	word = strings.ToLower(strings.Map(func(r rune) rune {
		if isApostrophe(r) {
			return '\''
		}
		return r
	}, word))
	return word, unicode.IsUpper(initial)
}

func isApostrophe(r rune) bool {
	switch r {
	case '\'', '’', '‘', 'ʼ', '`', '´':
		return true
	default:
		return false
	}
}

func isPlainWord(word string) bool {
	return !strings.ContainsFunc(word, func(r rune) bool {
		return !unicode.IsLetter(r) && r != '\'' && r != '-'
	})
}
