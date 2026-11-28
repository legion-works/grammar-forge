//go:build cgo && ORT

package gector

import "strings"

// PastParticipleLookup uses the model vocabulary for the chat tense guard.
// The lookup does not change the suggestions from the decoder.
func (g *GECToR) PastParticipleLookup() func(string) bool {
	participles := make(map[string]struct{})
	for _, transformations := range g.vocab {
		for tag, target := range transformations {
			if strings.HasSuffix(tag, "_VBN") {
				participles[strings.ToLower(target)] = struct{}{}
			}
		}
	}
	return func(word string) bool {
		_, exists := participles[word]
		return exists
	}
}
