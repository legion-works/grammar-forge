package correction

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// AutoVocabularyRules selects the words to hide. A word is hidden if one of the two rules selects it.
type AutoVocabularyRules struct {
	// MinFlags is the minimum number of recorded edits. 0 turns the rule off.
	MinFlags int
	// TypoGuard keeps typing errors out of the set. For MinFlags, a word that is near a recorded candidate is a
	// typing error. For MinIgnored, only a letter too many, a letter too few, or an exchange of two letters is one.
	TypoGuard bool
	// MinIgnored is the minimum number of corrections with an ignored edit. 0 turns the rule off.
	MinIgnored int
}

// AutoVocabularyStore reads spelling history and records accepts that can change it.
type AutoVocabularyStore interface {
	AutoVocabularyWords(ctx context.Context, rules AutoVocabularyRules) (words map[string]struct{}, ignoredWords int, err error)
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
func (s *Service) StartAutoVocabulary(ctx context.Context, store AutoVocabularyStore, rules AutoVocabularyRules, period time.Duration) {
	if rules.MinFlags <= 0 && rules.MinIgnored <= 0 {
		return
	}
	if period <= 0 {
		period = 5 * time.Minute
	}
	vocabulary := &autoVocabulary{store: store}
	vocabulary.refresh(ctx, s.log, rules)
	s.autoVocabulary = vocabulary
	go func() {
		ticker := time.NewTicker(period)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				vocabulary.refresh(ctx, s.log, rules)
			}
		}
	}()
}

func (vocabulary *autoVocabulary) refresh(ctx context.Context, log *slog.Logger, rules AutoVocabularyRules) {
	vocabulary.mu.Lock()
	vocabulary.acceptsDuringRefresh = make(map[string]struct{})
	vocabulary.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, rejectSuppressorRefreshTimeout)
	defer cancel()
	words, ignoredWords, err := vocabulary.store.AutoVocabularyWords(ctx, rules)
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
	log.Info("auto vocabulary rebuilt", "size", size, "ignored_rule_words", ignoredWords)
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

// filter keeps a suggestion with a fix from the user dictionary. The user added that word, but the vocabulary
// only learned the word in the text, possibly from a typing error that stayed in two messages.
func (vocabulary *autoVocabulary) filter(text string, normal, combined []Suggestion, userFixes map[Span]bool) ([]Suggestion, []Suggestion) {
	vocabulary.mu.RLock()
	defer vocabulary.mu.RUnlock()
	if len(vocabulary.words) == 0 {
		return normal, combined
	}
	drop := func(suggestion Suggestion) bool {
		if suggestion.RuleID != "SpellCheck" || userFixes[suggestion.Span] {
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
