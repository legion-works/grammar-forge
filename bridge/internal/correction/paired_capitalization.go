package correction

import (
	"slices"
	"strings"
	"unicode"
)

type pairedCapitalizationConfig struct {
	minimumConfidence float64
}

type correctionCandidates struct {
	suggestions     []Suggestion
	capitalizations []Suggestion
	fastGroups      [][]Suggestion
}

func (c correctionCandidates) clone() correctionCandidates {
	c.suggestions = slices.Clone(c.suggestions)
	c.capitalizations = slices.Clone(c.capitalizations)
	c.fastGroups = slices.Clone(c.fastGroups)
	for i, group := range c.fastGroups {
		c.fastGroups[i] = slices.Clone(group)
	}
	return c
}

// SetFastPathPairedCapitalization sets the minimum confidence for a paired edit.
// Call this method before the service accepts requests.
func (s *Service) SetFastPathPairedCapitalization(enabled bool, minimumConfidence float64) {
	s.pairedCapitalization = nil
	if enabled && minimumConfidence >= 0 && minimumConfidence <= 1 {
		s.pairedCapitalization = &pairedCapitalizationConfig{minimumConfidence: minimumConfidence}
	}
}

func (c *pairedCapitalizationConfig) rejectedGECToRCapitalizations(text string, suggestions []Suggestion) []Suggestion {
	var candidates []Suggestion
	for _, suggestion := range suggestions {
		if suggestion.Model == ModelGECToR && suggestion.Confidence >= c.minimumConfidence && isMidSentenceCapMisfire(text, suggestion) {
			candidates = append(candidates, suggestion)
		}
	}
	return candidates
}

func dropGECToRCapitalizationMisfires(text string, suggestions []Suggestion) []Suggestion {
	return slices.DeleteFunc(suggestions, func(s Suggestion) bool {
		return s.Model == ModelGECToR && isMidSentenceCapMisfire(text, s)
	})
}

// A capital letter alone does not make a sentence boundary. Apply the two edits
// together so the user cannot accept the capital letter without the punctuation.
// In the W&I holdout, the pairs added 94 correct edits and flagged no new sentences.
func pairFastPathCapitalizations(text string, selected, capitalizations []Suggestion, chat *fastPathChatContext) []Suggestion {
	var paired []Suggestion
	for _, capitalization := range capitalizations {
		if capitalization.Span.ValidateText(text) != nil {
			continue
		}
		current := selected
		if paired != nil {
			current = paired
		}
		if slices.ContainsFunc(current, func(s Suggestion) bool {
			return capitalizationSpansConflict(s.Span, capitalization.Span)
		}) {
			continue
		}
		for i, punctuation := range selected {
			if current[i].Span != punctuation.Span || current[i].Replacement != punctuation.Replacement {
				continue
			}
			if !createsCapitalizationBoundary(text, punctuation, capitalization.Span.Start) {
				continue
			}
			span := Span{Start: punctuation.Span.Start, End: capitalization.Span.End}
			if span.ValidateText(text) != nil || slices.ContainsFunc(current[:i], func(s Suggestion) bool {
				return capitalizationSpansConflict(s.Span, span)
			}) || slices.ContainsFunc(current[i+1:], func(s Suggestion) bool {
				return capitalizationSpansConflict(s.Span, span)
			}) {
				continue
			}
			replacement := punctuation.Replacement + text[punctuation.Span.End:capitalization.Span.Start] + capitalization.Replacement
			joint := Suggestion{
				Span: span, Replacement: replacement, Replacements: []string{replacement},
				Model: punctuation.Model, Category: punctuation.Category,
				Confidence: min(punctuation.Confidence, capitalization.Confidence),
			}
			if chat != nil && (chat.suppress(joint) || chat.suppress(punctuation)) {
				continue
			}
			if paired == nil {
				paired = slices.Clone(selected)
			}
			paired[i] = joint
			break
		}
	}
	if paired != nil {
		return paired
	}
	return selected
}

func capitalizationSpansConflict(first, second Span) bool {
	return overlaps(first, second) || zeroWidthSuggestionsConflict(first, second)
}

func createsCapitalizationBoundary(text string, punctuation Suggestion, capitalStart int) bool {
	if punctuation.Model != ModelHarper && punctuation.Model != ModelGECToR {
		return false
	}
	if punctuation.Span.ValidateText(text) != nil || punctuation.Span.End > capitalStart {
		return false
	}
	gap := text[punctuation.Span.End:capitalStart]
	if strings.TrimSpace(gap) != "" {
		return false
	}
	original := strings.TrimRightFunc(text[punctuation.Span.Start:punctuation.Span.End], unicode.IsSpace)
	replacement := strings.TrimRightFunc(punctuation.Replacement, unicode.IsSpace)
	return !endsWithSentencePunctuation(original) && endsWithSentencePunctuation(replacement) &&
		(len(gap) > 0 || len(replacement) < len(punctuation.Replacement))
}

func endsWithSentencePunctuation(text string) bool {
	return text != "" && strings.ContainsRune(".?!", rune(text[len(text)-1]))
}
