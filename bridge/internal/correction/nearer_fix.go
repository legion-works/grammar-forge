package correction

import (
	"slices"
	"strings"
)

// nearerFix returns the position of the suggested word that must be first, or 0 if the order stays.
// Harper often puts a word with a similar sound before the word that the user wanted to type: "chance" for "cahce".
// An exchange of two adjacent letters has priority. If the first word has two or more edits, a word with one edit
// comes before it. An adjacent key has no priority: it gives as many incorrect words as correct ones.
func nearerFix(word string, fixes []string) int {
	word = strings.ToLower(word)
	first := strings.ToLower(fixes[0])
	if isLetterExchange(word, first) {
		return 0
	}
	if i := slices.IndexFunc(fixes, func(fix string) bool { return isLetterExchange(word, strings.ToLower(fix)) }); i > 0 {
		return i
	}
	if word == first {
		return 0
	}
	// IndexFunc gives 0 if the first word has one edit, and -1 if no word has one.
	return max(0, slices.IndexFunc(fixes, func(fix string) bool { return isOneEdit(word, strings.ToLower(fix)) }))
}

// isLetterExchange is true if an exchange of two adjacent letters makes word from fix.
func isLetterExchange(word, fix string) bool {
	left, right := differentLetters(word, fix)
	return len(left) == 2 && len(right) == 2 && left[0] == right[1] && left[1] == right[0]
}

// isOneEdit is true for one letter too many, too few, or different.
func isOneEdit(word, fix string) bool {
	left, right := differentLetters(word, fix)
	return len(left) <= 1 && len(right) <= 1 && len(left)+len(right) > 0
}

// differentLetters removes the equal letters at the start and at the end of two words.
func differentLetters(word, fix string) (left, right []rune) {
	left, right = []rune(word), []rune(fix)
	for len(left) > 0 && len(right) > 0 && left[0] == right[0] {
		left, right = left[1:], right[1:]
	}
	for len(left) > 0 && len(right) > 0 && left[len(left)-1] == right[len(right)-1] {
		left, right = left[:len(left)-1], right[:len(right)-1]
	}
	return left, right
}
