package correction

import (
	"math"
	"slices"
	"strings"
	"unicode"
)

// GECToREditKind is a group of GECToR edits with one confidence limit.
type GECToREditKind string

// The kinds of GECToR edits, in the order in which gectorEditKind tests them.
const (
	GECToRPunctuation GECToREditKind = "punctuation"
	GECToRCase        GECToREditKind = "case"
	GECToRAppend      GECToREditKind = "append"
	GECToRDelete      GECToREditKind = "delete"
	GECToRForm        GECToREditKind = "form"
	GECToRReplace     GECToREditKind = "replace"
)

// GECToREditKinds are the names that a setting can use.
var GECToREditKinds = []GECToREditKind{
	GECToRPunctuation, GECToRCase, GECToRAppend, GECToRDelete, GECToRForm, GECToRReplace,
}

// GECToRChatLimits gives the minimum confidence for each kind. A kind that is
// not in the map has only the general minimum.
type GECToRChatLimits map[GECToREditKind]float64

// GECToRKindOff is the limit that hides all edits of a kind.
var GECToRKindOff = math.Inf(1)

// SetGECToRMinConfidence hides GECToR suggestions with a confidence below minimum.
// The service ignores a value that is not in [0,1].
// Call this method before the service accepts requests.
func (s *Service) SetGECToRMinConfidence(minimum float64) {
	s.gectorMinConfidence = 0
	if minimum >= 0 && minimum <= 1 {
		s.gectorMinConfidence = minimum
	}
}

// SetGECToRChatMinConfidence sets higher limits for the requests of chat clients.
// Call this method before the service accepts requests.
func (s *Service) SetGECToRChatMinConfidence(limits GECToRChatLimits) {
	s.gectorChatLimits = limits
}

// usesGECToRChatLimits also selects the cache key, because these limits make the
// answer for a sentence different between the clients.
func (s *Service) usesGECToRChatLimits(source Source) bool {
	return len(s.gectorChatLimits) > 0 && (source == SourceOpenCode || source == SourceVencord)
}

// dropLowConfidenceGECToR must run before the merge. After the merge, a hidden
// GECToR edit could already have removed a Harper edit on the same span.
func (s *Service) dropLowConfidenceGECToR(req Request, suggestions []Suggestion) []Suggestion {
	chat := s.usesGECToRChatLimits(req.Source)
	low := func(suggestion Suggestion) bool {
		if suggestion.Model != ModelGECToR {
			return false
		}
		minimum := s.gectorMinConfidence
		if span := suggestion.Span; chat && span.ValidateText(req.Text) == nil {
			minimum = max(minimum, s.gectorChatLimits[gectorEditKind(req.Text[span.Start:span.End], suggestion)])
		}
		return suggestion.Confidence < minimum
	}
	if !chat {
		return filterSuggestions(suggestions, low)
	}
	// Different limits can hide a new full stop and keep the capital letter after it, or the reverse.
	return filterSuggestions(suggestions, func(suggestion Suggestion) bool {
		return low(suggestion) || slices.ContainsFunc(suggestions, func(other Suggestion) bool {
			return (startsNewSentence(req.Text, suggestion, other) || startsNewSentence(req.Text, other, suggestion)) && low(other)
		})
	})
}

// startsNewSentence is true if the first edit ends a sentence and the second
// edit gives the next word a capital letter.
func startsNewSentence(text string, punctuation, capital Suggestion) bool {
	span := capital.Span
	return span.ValidateText(text) == nil && capitalizesFirstRune(text[span.Start:span.End], capital.Replacement) &&
		createsCapitalizationBoundary(text, punctuation, span.Start)
}

func gectorEditKind(original string, suggestion Suggestion) GECToREditKind {
	before, after := lettersAndDigits(original), lettersAndDigits(suggestion.Replacement)
	switch {
	case before == after:
		return GECToRPunctuation
	case strings.HasPrefix(suggestion.RuleID, "GECTOR_TRANSFORM_CASE_") || strings.EqualFold(before, after):
		return GECToRCase
	case suggestion.RuleID == "GECTOR_APPEND":
		return GECToRAppend
	case suggestion.RuleID == "GECTOR_DELETE" || suggestion.Replacement == "":
		return GECToRDelete
	case strings.HasPrefix(suggestion.RuleID, "GECTOR_TRANSFORM_"):
		return GECToRForm
	default:
		return GECToRReplace
	}
}

func lettersAndDigits(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, text)
}
