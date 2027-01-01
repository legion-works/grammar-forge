package correction

import (
	"math"
	"slices"
	"strings"
	"unicode"
)

// GECToREditKind is a group of GECToR edits with one confidence limit.
type GECToREditKind string

// The kinds of GECToR edits, in the order in which gectorEditKind tests them. The last four
// are parts of append, form, and replace. Without a limit of its own, a part has the limit of its kind.
const (
	GECToRPunctuation GECToREditKind = "punctuation"
	GECToRCase        GECToREditKind = "case"
	GECToRAppend      GECToREditKind = "append"
	GECToRDelete      GECToREditKind = "delete"
	GECToRForm        GECToREditKind = "form"
	GECToRReplace     GECToREditKind = "replace"
	GECToRBe          GECToREditKind = "be"
	GECToRAgreement   GECToREditKind = "agreement"
	GECToRTypo        GECToREditKind = "typo"
	GECToRTense       GECToREditKind = "tense"
)

// GECToREditKinds are the names that a setting can use.
var GECToREditKinds = []GECToREditKind{
	GECToRPunctuation, GECToRCase, GECToRAppend, GECToRDelete, GECToRForm, GECToRReplace,
	GECToRBe, GECToRAgreement, GECToRTypo, GECToRTense,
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
	return len(s.gectorChatLimits) > 0 && isChatSource(source)
}

func isChatSource(source Source) bool {
	return source == SourceOpenCode || source == SourceVencord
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
			limit := s.gectorChatLimits.minimum(req.Text[span.Start:span.End], suggestion)
			if requiresVerbForm(req.Text, span, suggestion.RuleID) {
				limit = s.gectorChatLimits[GECToRForm]
			}
			minimum = max(minimum, limit)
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

func (limits GECToRChatLimits) minimum(original string, suggestion Suggestion) float64 {
	kind := gectorEditKind(original, suggestion)
	if minimum, ok := limits[gectorEditPart(kind, original, suggestion)]; ok {
		return minimum
	}
	return limits[kind]
}

// gectorEditPart finds the edits of a kind that are more or less often correct in chat messages than the others.
// It gives an empty result for the other edits.
func gectorEditPart(kind GECToREditKind, original string, suggestion Suggestion) GECToREditKind {
	before, after := strings.ToLower(strings.TrimSpace(original)), strings.ToLower(strings.TrimSpace(suggestion.Replacement))
	switch {
	case kind == GECToRAppend && addsBeAfterPronoun(before, after):
		return GECToRBe
	case kind == GECToRReplace && slices.Contains(agreementPairs, [2]string{min(before, after), max(before, after)}):
		return GECToRAgreement
	case kind == GECToRReplace && isTypoRepair(before, after):
		return GECToRTypo
	case kind == GECToRForm && changesTense(suggestion.RuleID):
		return GECToRTense
	default:
		return ""
	}
}

// Each pair is in alphabetical order.
var agreementPairs = [][2]string{
	{"a", "an"}, {"are", "is"}, {"do", "does"}, {"has", "have"}, {"that", "those"}, {"these", "this"}, {"was", "were"},
}

// changesTense is true for each change of a verb form, but not for one between "go" and "goes".
// Such a change depends on the time that the writer means, and a short message frequently does not tell it.
func changesTense(ruleID string) bool {
	form, ok := strings.CutPrefix(ruleID, "GECTOR_TRANSFORM_VERB_")
	return ok && form != "VB_VBZ" && form != "VBZ_VB"
}

func addsBeAfterPronoun(before, after string) bool {
	switch before {
	case "i":
		return after == "i am"
	case "he", "she", "it":
		return after == before+" is"
	case "you", "we", "they":
		return after == before+" are"
	default:
		return false
	}
}

// isTypoRepair is false for two prepositions, because "on" and "in" are one letter apart and both are words.
// It is false for a word that contains the other one: "cause" and "because" are two words, not a typing error.
func isTypoRepair(before, after string) bool {
	if !isShortASCIISpellingWord(before) || !isShortASCIISpellingWord(after) || (isPreposition(before) && isPreposition(after)) {
		return false
	}
	distance := spellingEditDistance(before, after)
	return len(before) >= 2 && distance == 1 ||
		len(before) >= 5 && distance == 2 && !strings.Contains(before, after) && !strings.Contains(after, before)
}

func isPreposition(word string) bool {
	switch word {
	case "about", "above", "across", "after", "against", "along", "among", "around", "as", "at", "before", "behind",
		"below", "beside", "besides", "between", "beyond", "by", "despite", "down", "during", "except", "for", "from",
		"in", "inside", "into", "like", "near", "of", "off", "on", "onto", "outside", "over", "past", "per",
		"regarding", "round", "since", "than", "through", "throughout", "till", "to", "toward", "towards", "under",
		"until", "up", "upon", "via", "with", "within", "without":
		return true
	default:
		return false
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
