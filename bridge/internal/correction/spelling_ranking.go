package correction

import "slices"

const maxSpellingRankWordLength = 32

// SetFastPathSpellRanking enables the spelling filter. Call it before the service accepts requests.
func (s *Service) SetFastPathSpellRanking(enabled bool) {
	s.fastPathSpellRanking = enabled
}

// filterAmbiguousHarperSpelling makes a new slice if it drops an edit.
// It does not change the input, so the next preview can use the full list.
func filterAmbiguousHarperSpelling(text string, suggestions []Suggestion) []Suggestion {
	var kept []Suggestion
	for index, suggestion := range suggestions {
		if ambiguousHarperSpelling(text, suggestion, suggestions) {
			if kept == nil {
				kept = make([]Suggestion, 0, len(suggestions)-1)
				kept = append(kept, suggestions[:index]...)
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

// ambiguousHarperSpelling uses equal case-folded distances for the first two
// different candidates as a sign of ambiguity. A conflicting GECToR edit or
// a candidate less than two edits away is sufficient to keep the suggestion.
// The source and all candidates must have 1 to 32 ASCII letters.
func ambiguousHarperSpelling(text string, suggestion Suggestion, suggestions []Suggestion) bool {
	const maxCandidates = 5
	if suggestion.Model != ModelHarper || suggestion.Category != CategorySpelling ||
		len(suggestion.Replacements) < 2 || len(suggestion.Replacements) > maxCandidates ||
		suggestion.Replacements[0] != suggestion.Replacement || suggestion.Span.ValidateText(text) != nil {
		return false
	}
	word := text[suggestion.Span.Start:suggestion.Span.End]
	if !asciiSpellingRankWord(word) {
		return false
	}
	for _, other := range suggestions {
		if other.Model == ModelGECToR && suggestionSpansConflict(suggestion.Span, other.Span) {
			return false
		}
	}

	// Keep the edit if any candidate can fix a one-letter error or a transposition.
	var distinct [maxCandidates]string
	count, firstDistance := 0, 0
	for _, candidate := range suggestion.Replacements {
		if !asciiSpellingRankWord(candidate) {
			return false
		}
		if slices.Contains(distinct[:count], candidate) {
			continue
		}
		distance := spellingRankDistance(word, candidate)
		if distance < 2 || (count == 1 && distance != firstDistance) {
			return false
		}
		if count == 0 {
			firstDistance = distance
		}
		distinct[count] = candidate
		count++
	}
	return count >= 2
}

// Limit distance calculation to short ASCII words to bound the cost of the filter.
func asciiSpellingRankWord(word string) bool {
	if len(word) == 0 || len(word) > maxSpellingRankWordLength {
		return false
	}
	for index := range len(word) {
		letter := word[index] | 0x20
		if letter < 'a' || letter > 'z' {
			return false
		}
	}
	return true
}

// Use optimal string alignment so that an adjacent transposition costs one edit.
func spellingRankDistance(source, candidate string) int {
	var rows [3][maxSpellingRankWordLength + 1]int
	twoBack, previous, current := &rows[0], &rows[1], &rows[2]
	for j := range len(candidate) + 1 {
		previous[j] = j
	}
	for i := 1; i <= len(source); i++ {
		current[0] = i
		left := source[i-1] | 0x20
		for j := 1; j <= len(candidate); j++ {
			right := candidate[j-1] | 0x20
			substitution := previous[j-1]
			if left != right {
				substitution++
			}
			distance := min(current[j-1]+1, previous[j]+1, substitution)
			if i > 1 && j > 1 && left == candidate[j-2]|0x20 && right == source[i-2]|0x20 {
				distance = min(distance, twoBack[j-2]+1)
			}
			current[j] = distance
		}
		twoBack, previous, current = previous, current, twoBack
	}
	return previous[len(candidate)]
}
