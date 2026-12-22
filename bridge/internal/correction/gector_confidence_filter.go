package correction

// SetGECToRMinConfidence hides GECToR suggestions with a confidence below minimum.
// The service ignores a value that is not in [0,1].
// Call this method before the service accepts requests.
func (s *Service) SetGECToRMinConfidence(minimum float64) {
	s.gectorMinConfidence = 0
	if minimum >= 0 && minimum <= 1 {
		s.gectorMinConfidence = minimum
	}
}

// dropLowConfidenceGECToR must run before the merge. After the merge, a hidden
// GECToR edit could already have removed a Harper edit on the same span.
func (s *Service) dropLowConfidenceGECToR(suggestions []Suggestion) []Suggestion {
	return filterSuggestions(suggestions, func(suggestion Suggestion) bool {
		return suggestion.Model == ModelGECToR && suggestion.Confidence < s.gectorMinConfidence
	})
}
