package correction

import (
	_ "embed"
	"strings"
	"unicode/utf8"
)

// afrikaansLexicon has one word on each line, sorted by bytes. A mark after the word shows its relation
// to English. The word list of the English side is too large to embed, thus
// bridge/scripts/build-afrikaans-lexicon.sh calculates the marks.
//
//go:embed afrikaans_lexicon.txt
var afrikaansLexicon string

type lexiconResult int

const (
	notInLexicon lexiconResult = iota
	alsoEnglish
	// nearEnglish is an Afrikaans word that can be a typing error in an English word.
	nearEnglish
	onlyAfrikaans
)

const (
	// minFarLetters is the length from which one word alone is sufficient proof.
	minFarLetters = 5
	// maxLexiconWords limits the time, because each word is a search in 1.7 MB of text.
	maxLexiconWords = 1000
	// maxCompoundParts limits the time for one word, because a word can have any number of hyphens.
	maxCompoundParts = 4
)

// usesAfrikaansLexicon finds sentences in which a minimum of two of three words are only Afrikaans.
// It is for short texts, such as labels and headings, which frequently have no usual Afrikaans word.
// The caller makes sure that the sentence has no English grammar word.
func usesAfrikaansLexicon(sentence string, words int) bool {
	if words > maxLexiconWords {
		return false
	}
	groups := afrikaansWordGroups()
	afrikaans, usual, other := 0, 0, 0
	proof, weakProof := false, false
	for word := range sentenceWords(sentence) {
		result := lookUpAfrikaans(word.text)
		switch {
		case result == onlyAfrikaans:
			afrikaans++
			proof = true
		case result == nearEnglish:
			afrikaans++
			weakProof = weakProof || !word.name
		case groups[word.text] != "":
			usual++
		case result == notInLexicon && !word.name:
			other++
		}
		if 3*other > words {
			return false // The remaining words cannot change the result.
		}
	}
	// One word that is near to English can be a typing error ("goed job mate") or a name ("El"). It is
	// sufficient only together with a different usual word, and not in a text of one or two words.
	if !proof && words > 2 {
		proof = afrikaans > 1 || weakProof && usual > 0
	}
	return proof && 2*other <= afrikaans
}

func lookUpAfrikaans(word string) lexiconResult {
	result := searchAfrikaansLexicon(word)
	hyphens := strings.Count(word, "-")
	if result != notInLexicon || hyphens == 0 || hyphens >= maxCompoundParts {
		return result
	}
	// The list does not have most compounds with a hyphen. One part can be English or a name, as in
	// "WhatsApp-nommer", if a different part is sufficient proof.
	found, unknown, sufficient := false, false, false
	for part := range strings.SplitSeq(word, "-") {
		if part == "" {
			continue
		}
		switch searchAfrikaansLexicon(part) {
		case onlyAfrikaans:
			sufficient = true
		case nearEnglish:
			found = true
		case alsoEnglish:
		case notInLexicon:
			unknown = true
		}
	}
	switch {
	case !sufficient && (unknown || !found):
		return notInLexicon
	case utf8.RuneCountInString(word) < minFarLetters:
		return nearEnglish
	default:
		return onlyAfrikaans
	}
}

// lexiconEntry removes the mark. It does not use strings.TrimRight, because that makes a search slower.
func lexiconEntry(line string) string {
	return strings.TrimSuffix(strings.TrimSuffix(line, "="), "~")
}

// searchAfrikaansLexicon reads the embedded text directly. A map of these words uses many megabytes of memory.
func searchAfrikaansLexicon(word string) lexiconResult {
	low, high := 0, len(afrikaansLexicon)
	for low < high {
		middle := low + (high-low)/2
		start := low + strings.LastIndexByte(afrikaansLexicon[low:middle], '\n') + 1
		end := middle + strings.IndexByte(afrikaansLexicon[middle:], '\n')
		line := afrikaansLexicon[start:end]
		entry := lexiconEntry(line)
		switch strings.Compare(entry, word) {
		case -1:
			low = end + 1
		case 1:
			high = start
		default:
			switch line[len(entry):] {
			case "=":
				return alsoEnglish
			case "~":
				return nearEnglish
			default:
				return onlyAfrikaans
			}
		}
	}
	return notInLexicon
}
