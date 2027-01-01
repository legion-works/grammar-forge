package correction

import (
	"slices"
	"strings"
	"unicode"
)

// requiresVerbForm is true if the sentence decides the form of the verb in the span.
// "Can you checked" and "he is work" are errors, for each time that the writer means. "I go back" can be correct.
func requiresVerbForm(text string, span Span, ruleID string) bool {
	change, ok := strings.CutPrefix(ruleID, "GECTOR_TRANSFORM_VERB_")
	if !ok || span.ValidateText(text) != nil {
		return false
	}
	from, to, _ := strings.Cut(change, "_")
	before := wordsBefore(text[:span.Start])
	auxiliary := governingAuxiliary(before)
	switch to {
	case "VB":
		// "Does running this help?" is correct.
		return from != "VBG" && (slices.Contains(modalVerbs, auxiliary) || endsWithInfinitiveTo(before))
	case "VBG":
		return slices.Contains(formsOfBe, auxiliary)
	case "VBN", "VBD":
		// The model also gives the tag of the participle for a simple past such as "sent".
		if auxiliary != "" {
			return to == "VBN" && slices.Contains(formsOfHave, auxiliary) || from == "VB" && slices.Contains(formsOfBe, auxiliary)
		}
		if len(before) == 0 || !isSubjectPronoun(before[len(before)-1]) {
			return false
		}
		switch from {
		case "VBN":
			// "I seen it" has no auxiliary.
			return !slices.ContainsFunc(before, func(word string) bool { return auxiliaryOf(word) != "" })
		case "VB":
			// "He send it" has no ending.
			subject, rest := before[len(before)-1], before[:len(before)-1]
			return isThirdPersonPronoun(subject) && startsClause(rest) || subject != "you" &&
				!isStateVerb(strings.ToLower(text[span.Start:span.End])) && tellsPastTimeOfVerb(rest, wordsAfter(text[span.End:]))
		}
	}
	return false
}

var (
	modalVerbs  = []string{"can", "could", "did", "do", "does", "may", "might", "must", "shall", "should", "will", "would"}
	formsOfBe   = []string{"am", "are", "be", "been", "is", "was", "were"}
	formsOfHave = []string{"had", "has", "have"}
)

// governingAuxiliary gives the auxiliary that decides the form of the next word, without its "n't".
// Adverbs can be between the two words. In a question, the subject is between them.
func governingAuxiliary(before []string) string {
	question := false
	for i := len(before) - 1; i >= 0; i-- {
		word := before[i]
		if isMidVerbAdverb(word) {
			continue
		}
		if auxiliary := auxiliaryOf(word); auxiliary != "" {
			// "All that you can do is wait" and "have it send a message" are correct. "It will be send" is not.
			if question && !startsClause(before[:i]) ||
				question && before[i+1] == "it" && slices.Contains(formsOfHave, auxiliary) ||
				slices.Contains(formsOfBe, auxiliary) && endsWithDo(before[:i]) {
				return ""
			}
			return auxiliary
		}
		if question || !isSubjectPronoun(word) {
			return ""
		}
		question = true
	}
	return ""
}

// endsWithInfinitiveTo is true for "I want to" and "for me to". After "due to" and "set it to", a participle can be correct.
func endsWithInfinitiveTo(before []string) bool {
	if len(before) < 2 || before[len(before)-1] != "to" {
		return false
	}
	switch before[len(before)-2] {
	case "want", "wants", "wanted", "need", "needs", "needed", "have", "has", "had", "going", "try", "tries", "tried", "trying",
		"able", "supposed", "me", "you", "him", "her", "us", "them":
		return true
	default:
		return false
	}
}

func auxiliaryOf(word string) string {
	switch word {
	case "can't", "cannot", "cant":
		return "can"
	case "won't", "wont":
		return "will"
	case "shan't":
		return "shall"
	}
	for _, ending := range []string{"n't", "nt"} {
		if stem, ok := strings.CutSuffix(word, ending); ok && isAuxiliary(stem) {
			return stem
		}
	}
	// "'s" and "'d" have more than one meaning.
	for ending, auxiliary := range map[string]string{"'ve": "have", "'ll": "will", "'re": "are", "'m": "am"} {
		if stem, ok := strings.CutSuffix(word, ending); ok && isSubjectPronoun(stem) {
			return auxiliary
		}
	}
	if isAuxiliary(word) {
		return word
	}
	return ""
}

func isAuxiliary(word string) bool {
	return slices.Contains(modalVerbs, word) || slices.Contains(formsOfBe, word) || slices.Contains(formsOfHave, word)
}

func isSubjectPronoun(word string) bool {
	switch word {
	case "i", "you", "we", "they":
		return true
	default:
		return isThirdPersonPronoun(word)
	}
}

func isThirdPersonPronoun(word string) bool {
	return word == "he" || word == "she" || word == "it"
}

func isMidVerbAdverb(word string) bool {
	switch word {
	case "not", "never", "ever", "just", "also", "already", "always", "still", "even", "really", "only", "now":
		return true
	default:
		return false
	}
}

// startsClause is true if the next word can be the first word of a clause.
func startsClause(before []string) bool {
	if len(before) == 0 {
		return true
	}
	switch before[len(before)-1] {
	case "and", "but", "or", "so", "because", "when", "if", "then", "that", "what", "why", "how", "where", "who",
		"yesterday", "today":
		return true
	default:
		return false
	}
}

// tellsPastTimeOfVerb is true for "yesterday I send it", "last week we send it", and "I send it two days ago".
// It is false if the subject does not start a clause: "make sure they send the report from yesterday".
func tellsPastTimeOfVerb(beforeSubject, afterVerb []string) bool {
	// Directly before the subject, a time has one or two words that matter: "yesterday", "days ago", "last week".
	adjacent := beforeSubject[max(0, len(beforeSubject)-2):]
	if len(adjacent) == 2 && adjacent[1] != "yesterday" && adjacent[1] != "ago" && adjacent[0] != "last" {
		adjacent = nil
	}
	return tellsPastTime(adjacent) || startsClause(beforeSubject) && tellsPastTime(afterVerb)
}

// isStateVerb is true for verbs that tell what is now: "I need the report from yesterday".
func isStateVerb(verb string) bool {
	return slices.Contains([]string{"have", "know", "like", "mean", "need", "remember", "see", "think", "want"}, verb)
}

// endsWithDo is true for "all that you can do" and "what you need to do now".
func endsWithDo(words []string) bool {
	for i := len(words) - 1; i >= 0; i-- {
		if !isMidVerbAdverb(words[i]) {
			return slices.Contains([]string{"do", "does", "did"}, words[i])
		}
	}
	return false
}

// tellsPastTime is true for "yesterday", "two days ago", and "last week".
// In "the report from yesterday" and "the same as last time", the words do not tell the time of the verb.
func tellsPastTime(words []string) bool {
	for i, word := range words {
		first := i
		if word == "ago" {
			first = max(0, i-2) // "two days ago"
		}
		if first > 0 && slices.Contains([]string{"as", "from", "like", "of", "since", "than"}, words[first-1]) {
			continue
		}
		if word == "yesterday" || word == "ago" ||
			word == "last" && i+1 < len(words) && slices.Contains([]string{"night", "week", "month", "year", "time"}, words[i+1]) {
			return true
		}
	}
	return false
}

const clauseMarks = ".!?,;:\n"

// wordsBefore gives the words of the last clause in lower case.
func wordsBefore(text string) []string {
	return lowerWords(text[strings.LastIndexAny(text, clauseMarks)+1:])
}

// wordsAfter gives the words of the first clause in lower case.
func wordsAfter(text string) []string {
	if i := strings.IndexAny(text, clauseMarks); i >= 0 {
		text = text[:i]
	}
	return lowerWords(text)
}

func lowerWords(text string) []string {
	text = strings.ToLower(strings.ReplaceAll(text, "’", "'"))
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' })
}
