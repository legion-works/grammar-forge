package correction

import (
	"slices"
	"strings"
)

// wordLister gives the words of the user dictionary.
type wordLister interface {
	Words() []string
}

const maxSpellingFixes = 5

// repairFixes changes the suggested words of SpellCheck suggestions. It must run before the filters that compare
// the word with its fixes.
func (f *spellingNoiseFilter) repairFixes(suggestions []Suggestion) []Suggestion {
	repaired := suggestions
	for i, suggestion := range suggestions {
		if suggestion.RuleID != "SpellCheck" || suggestion.NoCandidate || suggestion.Span.ValidateText(f.text) != nil {
			continue
		}
		word := f.text[suggestion.Span.Start:suggestion.Span.End]
		fixes := suggestion.Replacements
		if len(fixes) == 0 {
			fixes = []string{suggestion.Replacement}
		}
		if slices.ContainsFunc(fixes, f.isUserWord) {
			f.userFixes[suggestion.Span] = true
		}
		userWord := f.nearestUserWord(word, fixes)
		capitals := isCapitals(word)
		nearer := 0
		if userWord == "" && !f.isUserWord(fixes[0]) {
			nearer = nearerFix(word, fixes)
		}
		if userWord == "" && nearer == 0 && !capitals {
			continue
		}
		fixes = slices.Clone(fixes)
		listed := ""
		if nearer > 0 {
			listed = fixes[0]
			fix := fixes[nearer]
			fixes = slices.Insert(slices.Delete(fixes, nearer, nearer+1), 0, fix)
		}
		if userWord != "" {
			f.userFixes[suggestion.Span] = true
			fixes = slices.DeleteFunc(fixes, func(fix string) bool { return strings.EqualFold(fix, userWord) })
			fixes = slices.Insert(fixes, 0, userWord)
			fixes = fixes[:min(len(fixes), maxSpellingFixes)]
		}
		if capitals {
			// Harper gives "Judgement" for "JUSGEMENT".
			for j, fix := range fixes {
				if upper := strings.ToUpper(fix); upper != word {
					fixes[j] = upper
				}
			}
		}
		if &repaired[0] == &suggestions[0] {
			repaired = slices.Clone(suggestions)
		}
		repaired[i].Replacement, repaired[i].Replacements, repaired[i].ListedReplacement = fixes[0], fixes, listed
	}
	return repaired
}

func (f *spellingNoiseFilter) isUserWord(fix string) bool {
	dictionary := f.service.allowlist
	return dictionary != nil && (dictionary.Contains(fix) || dictionary.Contains(withoutPossessive(fix)))
}

// nearestUserWord finds a word of the user dictionary that is nearer to the word in the text than each fix.
// Harper does not suggest these words: it gives "unify" for "uinifi", also with "unifi" in the user dictionary.
// A user word with an added "s" is usually a possessive without its apostrophe.
func (f *spellingNoiseFilter) nearestUserWord(word string, fixes []string) string {
	base := withoutPossessive(word)
	lister, ok := f.service.allowlist.(wordLister)
	if !ok || len(base) < 4 || !isShortASCIISpellingWord(base) {
		return ""
	}
	if f.userWords == nil {
		f.userWords = append([]string{}, lister.Words()...)
	}
	promotable := func(userWord string) bool { return len(userWord) >= 5 && isShortASCIISpellingWord(userWord) }
	nearest := len(base)
	var listed []string
	for _, fix := range fixes {
		letters := lettersAndDigits(withoutPossessive(fix))
		if !isShortASCIISpellingWord(letters) {
			// The distance calculation reads only ASCII letters, thus this fix can be nearer than a user word.
			return ""
		}
		// A user word in the list must not compete with itself, or it stays behind a farther word.
		i := slices.IndexFunc(f.userWords, func(userWord string) bool {
			return promotable(userWord) && strings.EqualFold(userWord, withoutPossessive(fix))
		})
		if i >= 0 {
			listed = append(listed, f.userWords[i])
			continue
		}
		nearest = min(nearest, spellingEditDistance(base, letters))
	}
	found := ""
	// If two user words have the same distance, the order of the fixes stays.
	for _, userWord := range slices.Concat(listed, f.userWords) {
		if !promotable(userWord) {
			continue
		}
		if base == word && strings.EqualFold(base, userWord+"s") {
			return matchCase(base[:len(userWord)], userWord) + "'s"
		}
		// The difference in length is the minimum distance.
		if difference := len(base) - len(userWord); max(difference, -difference) >= nearest {
			continue
		}
		if distance := spellingEditDistance(base, userWord); distance < nearest && (distance == 1 || 4*distance <= len(base)) {
			nearest, found = distance, userWord
		}
	}
	if found == "" {
		return ""
	}
	return matchCase(base, found) + word[len(base):]
}

func isCapitals(word string) bool {
	letters := lettersAndDigits(word)
	return len(letters) > 1 && isShortASCIISpellingWord(letters) && letters == strings.ToUpper(letters)
}
