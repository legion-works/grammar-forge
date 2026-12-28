package correction

import (
	"strings"
	"unicode"
)

// SetFastPathTerseChatFilter sets the filter for the response and the streaming preview.
// Call this method before the service accepts requests.
func (s *Service) SetFastPathTerseChatFilter(enabled bool) {
	s.terseChatFilter = enabled
}

// A limit for GECToRBe selects these edits for chat messages, thus the filter keeps them.
func (s *Service) filterFastPathTerseChat(req Request, suggestions []Suggestion) []Suggestion {
	_, keepsBe := s.gectorChatLimits[GECToRBe]
	keepsBe = keepsBe && s.usesGECToRChatLimits(req.Source)
	return filterTerseChat(req.Text, suggestions, keepsBe)
}

func filterTerseChat(text string, suggestions []Suggestion, keepsBe bool) []Suggestion {
	return filterSuggestions(suggestions, func(suggestion Suggestion) bool {
		if suggestion.Model != ModelGECToR || suggestion.Span.ValidateText(text) != nil {
			return false
		}
		original := text[suggestion.Span.Start:suggestion.Span.End]
		switch suggestion.RuleID {
		case "GECTOR_APPEND":
			if keepsBe && gectorEditPart(GECToRAppend, original, suggestion.Replacement) == GECToRBe {
				return false
			}
			word := strings.ToLower(terseChatInsertedWord(original, suggestion.Replacement))
			return isTerseChatArticle(word) || isTerseChatFunctionWord(word)
		case "GECTOR_REPLACE":
			return replacesTerseChatComma(original, suggestion.Replacement)
		default:
			return false
		}
	})
}

// The decoder includes the word adjacent to an insertion in the edit span.
// A word boundary is necessary to tell an insertion from a change to that word.
func terseChatInsertedWord(original, replacement string) string {
	original = strings.TrimSpace(original)
	replacement = strings.TrimSpace(replacement)
	if original == "" {
		return replacement
	}
	if suffix, ok := strings.CutPrefix(replacement, original); ok {
		if word := strings.TrimLeftFunc(suffix, unicode.IsSpace); word != suffix {
			return word
		}
	}
	if prefix, ok := strings.CutSuffix(replacement, original); ok {
		if word := strings.TrimRightFunc(prefix, unicode.IsSpace); word != prefix {
			return word
		}
	}
	return ""
}

func replacesTerseChatComma(original, replacement string) bool {
	if len(original) != len(replacement) {
		return false
	}
	for i := range len(original) {
		if original[i] != replacement[i] {
			return original[i] == ',' && replacement[i] == '.' && original[i+1:] == replacement[i+1:]
		}
	}
	return false
}

// The closed lists use the $APPEND_ tag vocabulary in Meyssa/gector-large-2024
// id2label.json. See the checksum in scripts/gector-ci.sha256.
func isTerseChatArticle(word string) bool {
	switch word {
	case "a", "an", "the":
		return true
	default:
		return false
	}
}

func isTerseChatFunctionWord(word string) bool {
	switch word {
	case "i", "me", "you", "he", "him", "she", "her", "it", "we", "us", "they", "them",
		"myself", "yourself", "himself", "itself", "ourselves", "themselves",
		"my", "your", "yours", "his", "its", "our", "their", "who", "whom", "whose", "what", "which",
		"this", "that", "these", "those", "there",
		"about", "above", "after", "against", "along", "among", "around", "as", "at", "before", "behind",
		"besides", "between", "by", "despite", "down", "during", "except", "for", "from", "in", "inside",
		"into", "like", "near", "of", "off", "on", "onto", "outside", "over", "past", "per", "regarding",
		"round", "since", "than", "through", "throughout", "till", "towards", "under", "until", "up", "upon",
		"with", "within", "without", "and", "but", "or", "yet", "so", "although", "because", "if", "once",
		"though", "when", "whenever", "where", "whether", "while",
		"am", "are", "be", "been", "being", "is", "was", "were", "do", "does", "did", "doing", "done",
		"have", "has", "had", "having", "can", "could", "may", "might", "must", "shall", "should", "will",
		"would", "need", "to":
		return true
	default:
		return false
	}
}
