package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/grammarforge/bridge/internal/correction"
)

// The typo guard compares the word with the first word of the engine, also if the bridge put a nearer word first.
const autoVocabularyQuery = `
	SELECT original, CASE WHEN ? THEN COALESCE(listed_replacement, replacement) ELSE '' END AS first_candidate,
	       COUNT(*), MAX(CASE WHEN signal = 'accepted' THEN 1 ELSE 0 END)
	FROM edits
	WHERE model = 'harper' AND rule_id = 'SpellCheck'
	GROUP BY original, first_candidate`

// The order puts all rows of one correction together, so that the reader can count it one time.
const ignoredWordsQuery = `
	SELECT original, correction_id
	FROM edits
	WHERE signal = 'ignored' AND model = 'harper' AND rule_id = 'SpellCheck'
	ORDER BY correction_id`

// AutoVocabularyWords returns the lowercased originals that a rule selects and that have no accepted edit.
// The number is the count of words that the MinIgnored rule selects.
func (s *SQLite) AutoVocabularyWords(ctx context.Context, rules correction.AutoVocabularyRules) (map[string]struct{}, int, error) {
	ignored := make(map[string]int)
	if rules.MinIgnored > 0 {
		var err error
		if ignored, err = s.ignoredCorrections(ctx); err != nil {
			return nil, 0, err
		}
	}
	rows, err := s.db.QueryContext(ctx, autoVocabularyQuery, rules.TypoGuard)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	type wordHistory struct {
		flags    int
		accepted bool
		near     bool // a candidate is near the word
		slip     bool // a candidate differs only by a letter too many, a letter too few, or an exchange
	}
	history := make(map[string]wordHistory)
	for rows.Next() {
		var original, candidate string
		var flags int
		var accepted bool
		if err := rows.Scan(&original, &candidate, &flags, &accepted); err != nil {
			return nil, 0, err
		}
		// SQLite lowercases only ASCII. Group case variants here to match the request filter.
		word := strings.ToLower(original)
		entry := history[word]
		entry.flags += flags
		entry.accepted = entry.accepted || accepted
		if rules.TypoGuard && candidate != "" {
			entry.near = entry.near || withinOneSpellingEdit(word, strings.ToLower(candidate)) || correction.IsNearSpelling(word, candidate)
			entry.slip = entry.slip || isSpellingSlip(word, strings.ToLower(candidate))
		}
		history[word] = entry
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	words := make(map[string]struct{})
	ignoredWords := 0
	for word, entry := range history {
		if entry.accepted {
			continue
		}
		// The user can leave the same typing error in more than one message. It must not become a word.
		byIgnored := rules.MinIgnored > 0 && ignored[word] >= rules.MinIgnored && !entry.slip
		if byIgnored {
			ignoredWords++
		}
		if byIgnored || (rules.MinFlags > 0 && entry.flags >= rules.MinFlags && !entry.near) {
			words[word] = struct{}{}
		}
	}
	return words, ignoredWords, nil
}

// ignoredCorrections returns the number of corrections with an ignored spelling edit for each lowercased original.
func (s *SQLite) ignoredCorrections(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, ignoredWordsQuery)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	counts := make(map[string]int)
	last := make(map[string]int64)
	for rows.Next() {
		var original string
		var correctionID int64
		if err := rows.Scan(&original, &correctionID); err != nil {
			return nil, err
		}
		word := strings.ToLower(original)
		if previous, seen := last[word]; !seen || previous != correctionID {
			counts[word]++
			last[word] = correctionID
		}
	}
	return counts, rows.Err()
}

// isSpellingSlip is true for one letter too many, one letter too few, or an exchange of two adjacent letters.
// A different letter counts only if its key touches the correct key: "evert" and "every". Other letters often
// make a different word: "wifi" and "wife". In a word of three letters or fewer, it never counts.
func isSpellingSlip(word, candidate string) bool {
	left, right := letters(word), letters(candidate)
	if string(left) == string(right) || !withinOneSpellingEdit(string(left), string(right)) {
		return false
	}
	if len(left) == len(right) && len(left) > 3 {
		first := 0
		for left[first] == right[first] {
			first++
		}
		if correction.IsNeighbourKey(left[first], right[first]) {
			return true
		}
	}
	slices.Sort(left)
	slices.Sort(right)
	return len(left) != len(right) || slices.Equal(left, right)
}

func letters(word string) []rune {
	return slices.DeleteFunc([]rune(word), func(r rune) bool { return !unicode.IsLetter(r) })
}

func withinOneSpellingEdit(word, candidate string) bool {
	left, right := []rune(word), []rune(candidate)
	if len(left) > len(right) {
		left, right = right, left
	}
	if len(right)-len(left) > 1 {
		return false
	}
	first := 0
	for first < len(left) && left[first] == right[first] {
		first++
	}
	if len(left) < len(right) {
		return slices.Equal(left[first:], right[first+1:])
	}
	return first == len(left) || slices.Equal(left[first+1:], right[first+1:]) ||
		(first+1 < len(left) && left[first] == right[first+1] && left[first+1] == right[first] &&
			slices.Equal(left[first+2:], right[first+2:]))
}

// LogAutoVocabularyAccept returns the original of the SpellCheck edit that it updates, if any.
func (s *SQLite) LogAutoVocabularyAccept(ctx context.Context, editID int64, appliedReplacement *string) (string, error) {
	var original sql.NullString
	err := s.db.QueryRowContext(ctx, updateSignalQuery+` RETURNING CASE WHEN rule_id = 'SpellCheck' THEN original END`,
		string(correction.SignalAccepted), time.Now().UnixMilli(), appliedReplacement, editID).Scan(&original)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("update signal: %w", err)
	}
	return original.String, nil
}
