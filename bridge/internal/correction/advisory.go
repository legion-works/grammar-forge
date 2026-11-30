package correction

import (
	"context"
	"sort"
)

// Keep advisory candidates out of LLM routing and the usual edit merge.
func partitionFastSuggestions(req Request, suggestions []Suggestion) (normal, advisory []Suggestion) {
	normal = filterSuggestions(suggestions, func(suggestion Suggestion) bool {
		if req.Advisory && (suggestion.NoCandidate || ambiguousHarperSpelling(req.Text, suggestion, suggestions)) {
			advisory = append(advisory, suggestion)
			return true
		}
		return suggestion.NoCandidate
	})
	return normal, advisory
}

func (s *Service) appendAdvisorySuggestions(ctx context.Context, text string, normal, candidates []Suggestion, chat *fastPathChatContext) []Suggestion {
	if len(candidates) == 0 {
		return normal
	}
	candidates = s.dropInvalidSpans(text, candidates)
	if chat != nil {
		candidates = chat.filter(candidates)
	}
	if s.allowlist != nil {
		candidates = s.dropAllowlisted(text, candidates)
	}
	if s.rejectSuppressor != nil {
		candidates = s.dropRejected(ctx, text, candidates)
	}
	// Exclude conflicts before merging advisories so a discarded advisory cannot hide another one.
	candidates = filterSuggestions(candidates, func(suggestion Suggestion) bool {
		for _, edit := range normal {
			if suggestionSpansConflict(suggestion.Span, edit.Span) {
				return true
			}
		}
		return false
	})
	advisories := deduplicateFinalizeSuggestions(mergeSuggestions(candidates))
	if len(advisories) == 0 {
		return normal
	}
	for i := range advisories {
		applyable := false
		advisories[i].Applyable = &applyable
	}
	combined := append(normal[:len(normal):len(normal)], advisories...)
	sort.SliceStable(combined, func(i, j int) bool {
		return combined[i].Span.Start < combined[j].Span.Start
	})
	return combined
}
