//go:build cgo

package harperffi

/*
#include <stdlib.h>
#include "harper_shim.h"
*/
import "C"

import (
	"log/slog"
	"slices"
	"strings"

	"github.com/grammarforge/bridge/internal/correction"
)

var _ correction.LongerWordFinder = (*Harper)(nil)

// HasLongerWord ignores letter case. The result is always false if Options.IndexWords is off.
// It does not use h.mu, thus it does not wait for a Harper check of a different request.
func (h *Harper) HasLongerWord(prefix string) bool {
	words := h.words.Load()
	return words != nil && hasLongerWord(*words, prefix)
}

func hasLongerWord(words []string, prefix string) bool {
	if prefix == "" {
		return false
	}
	prefix = foldDictionaryWord(prefix)
	index, found := slices.BinarySearch(words, prefix)
	if found {
		index++
	}
	return index < len(words) && strings.HasPrefix(words[index], prefix)
}

// Harper accepts a typographic apostrophe, but its dictionary contains only the ASCII one.
func foldDictionaryWord(word string) string {
	return strings.ToLower(strings.ReplaceAll(word, "’", "'"))
}

// indexWords makes a sorted list without duplicates. Harper's own prefix search reads all words
// for each call and does not ignore letter case. A nil dict selects the curated dictionary.
func indexWords(dict *C.MergedDict) *[]string {
	if dict == nil {
		dict = C.harper_create_merged_dict(nil)
		defer C.harper_free_merged_dict(dict)
	}
	raw := C.harper_get_dictionary_words(dict)
	if raw == nil {
		slog.Warn("Harper dictionary words are unavailable; suggestions for unfinished words stay visible")
		return nil
	}
	defer freeCString(raw)
	words := strings.Split(strings.TrimSuffix(foldDictionaryWord(C.GoString(raw)), "\n"), "\n")
	slices.Sort(words)
	words = slices.Compact(words)
	return &words
}
