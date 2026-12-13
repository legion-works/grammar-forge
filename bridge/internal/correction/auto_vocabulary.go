package correction

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// AutoVocabularyStore reads spelling history and records accepts that can change it.
type AutoVocabularyStore interface {
	AutoVocabularyWords(ctx context.Context, minimum int, guard bool) (map[string]struct{}, error)
	LogAutoVocabularyAccept(ctx context.Context, editID int64, appliedReplacement *string) (string, error)
}

type autoVocabulary struct {
	store AutoVocabularyStore
	mu    sync.RWMutex
	words map[string]struct{}
	// An accept during a read can be newer than the SQLite snapshot.
	acceptsDuringRefresh map[string]struct{}
}

// StartAutoVocabulary loads the first set before serving requests. Cancel ctx to stop refreshes.
func (s *Service) StartAutoVocabulary(ctx context.Context, store AutoVocabularyStore, minimum int, guard bool, period time.Duration) {
	if minimum <= 0 {
		return
	}
	if period <= 0 {
		period = 5 * time.Minute
	}
	vocabulary := &autoVocabulary{store: store}
	vocabulary.refresh(ctx, s.log, minimum, guard)
	s.autoVocabulary = vocabulary
	go func() {
		ticker := time.NewTicker(period)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				vocabulary.refresh(ctx, s.log, minimum, guard)
			}
		}
	}()
}

func (vocabulary *autoVocabulary) refresh(ctx context.Context, log *slog.Logger, minimum int, guard bool) {
	vocabulary.mu.Lock()
	vocabulary.acceptsDuringRefresh = make(map[string]struct{})
	vocabulary.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, rejectSuppressorRefreshTimeout)
	defer cancel()
	words, err := vocabulary.store.AutoVocabularyWords(ctx, minimum, guard)
	vocabulary.mu.Lock()
	if err == nil {
		for word := range vocabulary.acceptsDuringRefresh {
			delete(words, word)
		}
		vocabulary.words = words
	}
	vocabulary.acceptsDuringRefresh = nil
	size := len(vocabulary.words)
	vocabulary.mu.Unlock()

	if err != nil {
		log.Warn("auto vocabulary refresh failed; kept last set", "size", size)
		return
	}
	log.Info("auto vocabulary rebuilt", "size", size)
}

func (vocabulary *autoVocabulary) recordAccept(ctx context.Context, editID int64, appliedReplacement *string) error {
	original, err := vocabulary.store.LogAutoVocabularyAccept(ctx, editID, appliedReplacement)
	if err != nil || original == "" {
		return err
	}
	word := strings.ToLower(original)
	vocabulary.mu.Lock()
	delete(vocabulary.words, word)
	if vocabulary.acceptsDuringRefresh != nil {
		vocabulary.acceptsDuringRefresh[word] = struct{}{}
	}
	vocabulary.mu.Unlock()
	return nil
}

func (vocabulary *autoVocabulary) filter(text string, normal, combined []Suggestion) ([]Suggestion, []Suggestion) {
	vocabulary.mu.RLock()
	defer vocabulary.mu.RUnlock()
	if len(vocabulary.words) == 0 {
		return normal, combined
	}
	drop := func(suggestion Suggestion) bool {
		if suggestion.RuleID != "SpellCheck" {
			return false
		}
		_, known := vocabulary.words[strings.ToLower(text[suggestion.Span.Start:suggestion.Span.End])]
		return known
	}
	if len(normal) == len(combined) {
		filtered := filterSuggestions(normal, drop)
		return filtered, filtered
	}
	return filterSuggestions(normal, drop), filterSuggestions(combined, drop)
}
