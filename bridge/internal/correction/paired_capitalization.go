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
	suggestions                  []Suggestion
	capitalizations              []Suggestion
	advisoryCandidates           []Suggestion
	fastPathSuggestionsBySegment [][]Suggestion
	// These segments keep the fast path result after an LLM step, and their chat filters are complete.
	// finalize merges them because only the full text shows which word is the last one.
	chatFilteredSuggestionsBySegment [][]Suggestion
}

func (c correctionCandidates) clone() correctionCandidates {
	c.suggestions = slices.Clone(c.suggestions)
	c.capitalizations = slices.Clone(c.capitalizations)
	c.advisoryCandidates = slices.Clone(c.advisoryCandidates)
	c.fastPathSuggestionsBySegment = cloneSegments(c.fastPathSuggestionsBySegment)
	c.chatFilteredSuggestionsBySegment = cloneSegments(c.chatFilteredSuggestionsBySegment)
	return c
}

func cloneSegments(segments [][]Suggestion) [][]Suggestion {
	segments = slices.Clone(segments)
	for i, suggestions := range segments {
		segments[i] = slices.Clone(suggestions)
	}
	return segments
}

// SetFastPathPairedCapitalization sets the minimum confidence for a paired edit.
// Call this method before the service accepts requests.
func (s *Service) SetFastPathPairedCapitalization(enabled bool, minimumConfidence float64) {
	s.pairedCapitalization = nil
	if enabled && minimumConfidence >= 0 && minimumConfidence <= 1 {
		s.pairedCapitalization = &pairedCapitalizationConfig{minimumConfidence: minimumConfidence}
	}
}

func (c *pairedCapitalizationConfig) collectMidSentenceCapitalizations(text string, suggestions []Suggestion) []Suggestion {
	var candidates []Suggestion
	for _, suggestion := range suggestions {
		if suggestion.Model == ModelGECToR && suggestion.Confidence >= c.minimumConfidence && isMidSentenceCapMisfire(text, suggestion) {
			candidates = append(candidates, suggestion)
		}
	}
	return candidates
}

// A capital letter alone does not make a sentence boundary. Apply the two edits
// together so the user cannot accept the capital letter without the punctuation.
func pairFastPathCapitalizations(text string, selected, capitalizations []Suggestion, chat *fastPathChatContext, rejectJoint func(Suggestion) bool) []Suggestion {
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
			return suggestionSpansConflict(s.Span, capitalization.Span)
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
				return suggestionSpansConflict(s.Span, span)
			}) || slices.ContainsFunc(current[i+1:], func(s Suggestion) bool {
				return suggestionSpansConflict(s.Span, span)
			}) {
				continue
			}
			replacement := punctuation.Replacement + text[punctuation.Span.End:capitalization.Span.Start] + capitalization.Replacement
			joint := Suggestion{
				Span: span, Replacement: replacement, Replacements: []string{replacement},
				Model: punctuation.Model, Category: punctuation.Category,
				RuleID:     "GF_PAIRED_CAPITALIZATION",
				Confidence: min(punctuation.Confidence, capitalization.Confidence),
			}
			if chat != nil && (chat.suppress(joint) || chat.suppress(punctuation)) {
				continue
			}
			if rejectJoint != nil && rejectJoint(joint) {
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
	if endsWithSentencePunctuation(original) || !endsWithSentencePunctuation(replacement) ||
		(len(gap) == 0 && len(replacement) == len(punctuation.Replacement)) {
		return false
	}
	beforeTerminator := replacement[:len(replacement)-1]
	if beforeTerminator == "" {
		beforeTerminator = text[:punctuation.Span.Start]
	}
	return !strings.HasSuffix(beforeTerminator, ",")
}

func endsWithSentencePunctuation(text string) bool {
	return text != "" && isASCIISentenceTerminator(text[len(text)-1])
}
