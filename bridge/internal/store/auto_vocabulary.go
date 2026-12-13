package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/grammarforge/bridge/internal/correction"
)

const autoVocabularyQuery = `
	SELECT original, CASE WHEN ? THEN replacement ELSE '' END AS first_candidate,
	       COUNT(*), MAX(CASE WHEN signal = 'accepted' THEN 1 ELSE 0 END)
	FROM edits
	WHERE model = 'harper' AND rule_id = 'SpellCheck'
	GROUP BY original, first_candidate`

// AutoVocabularyWords returns the lowercased originals that meet the threshold and have no veto.
func (s *SQLite) AutoVocabularyWords(ctx context.Context, minimum int, guard bool) (map[string]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, autoVocabularyQuery, guard)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	type wordHistory struct {
		flags int
		veto  bool
	}
	history := make(map[string]wordHistory)
	for rows.Next() {
		var original, candidate string
		var flags int
		var accepted bool
		if err := rows.Scan(&original, &candidate, &flags, &accepted); err != nil {
			return nil, err
		}
		// SQLite lowercases only ASCII. Group case variants here to match the request filter.
		word := strings.ToLower(original)
		entry := history[word]
		entry.flags += flags
		entry.veto = entry.veto || accepted || (guard && candidate != "" && withinOneSpellingEdit(word, strings.ToLower(candidate)))
		history[word] = entry
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	words := make(map[string]struct{})
	for word, entry := range history {
		if entry.flags >= minimum && !entry.veto {
			words[word] = struct{}{}
		}
	}
	return words, nil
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
