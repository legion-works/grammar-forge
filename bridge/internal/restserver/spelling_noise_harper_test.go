//go:build cgo

package restserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/grammarforge/bridge/internal/harperffi"
	"github.com/grammarforge/bridge/internal/prompt"
	"github.com/grammarforge/bridge/internal/store"
	"github.com/stretchr/testify/require"
)

func TestSpellingNoiseSettingsWithHarper(t *testing.T) {
	h := harperffi.NewWithOptions(harperffi.Options{
		Markdown: true, Dialect: harperffi.DialectCode("british"), IndexWords: true,
	})
	t.Cleanup(h.Close)
	db, err := store.Open(filepath.Join(t.TempDir(), "corrections.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	for _, enabled := range []bool{false, true} {
		svc := correction.NewService(prompt.New(""), []correction.Corrector{h}, nil, db, "test", correction.EscalationPolicy{})
		svc.SetSentenceCache(8)
		svc.SetFastPathChatFilters(true)
		svc.SetFastPathSkipUnfinishedWord(enabled)
		svc.SetFastPathSkipNonProseSpelling(enabled)
		handler := New(Config{}, svc).Handler()
		for _, tc := range []struct {
			text, word string
			drop       bool
		}{
			{"I will see you tomorr", "tomorr", true},
			{"I will see you tomorow", "tomorow", false},
			{"I will see you tomorr ", "tomorr", false},
			{"I will see you tomorr.", "tomorr", false},
			{"Read the docs at /exampel today.", "exampel", true},
			{"Please re-chek the list today.", "chek", false},
		} {
			for _, path := range []string{"/correct", "/correct/stream"} {
				t.Run(fmt.Sprintf("%t%s/%s", enabled, path, tc.text), func(t *testing.T) {
					body := fmt.Sprintf(`{"text":%q,"advisory":true}`, tc.text)
					recorder := httptest.NewRecorder()
					handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
					require.Equal(t, http.StatusOK, recorder.Code)
					var payloads []string
					if path == "/correct" {
						payloads = []string{recorder.Body.String()}
					} else {
						for line := range strings.SplitSeq(recorder.Body.String(), "\n") {
							if payload, ok := strings.CutPrefix(line, "data: "); ok && strings.Contains(payload, `"suggestions"`) {
								payloads = append(payloads, payload)
							}
						}
						require.Len(t, payloads, 2, "one preview and one final response")
					}
					start := strings.Index(tc.text, tc.word)
					for _, payload := range payloads {
						var result correction.Correction
						require.NoError(t, json.Unmarshal([]byte(payload), &result))
						flagged := false
						for _, suggestion := range result.Suggestions {
							flagged = flagged || (suggestion.RuleID == "SpellCheck" &&
								suggestion.Span == correction.Span{Start: start, End: start + len(tc.word)})
						}
						require.Equal(t, !enabled || !tc.drop, flagged, "%s", payload)
					}
				})
			}
		}
	}
}
