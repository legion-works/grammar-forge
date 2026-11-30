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

func TestHarperNoCandidateAdvisoryWire(t *testing.T) {
	h := harperffi.New()
	t.Cleanup(h.Close)
	db, err := store.Open(filepath.Join(t.TempDir(), "corrections.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	svc := correction.NewService(prompt.New(""), []correction.Corrector{h}, nil, db, "test", correction.EscalationPolicy{})
	svc.SetSentenceCache(8)
	svc.SetFastPathChatFilters(true)
	handler := New(Config{}, svc).Handler()
	for _, tc := range []struct {
		name, text, option string
		wantCandidates     string
		wantAdvisory       bool
	}{
		{name: "missing opt-in", text: "I use qwzxkvbnmplrt daily. It works."},
		{name: "explicit false", text: "I use qwzxkvbnmplrt daily. It works.", option: `,"advisory":false`},
		{name: "opt-in", text: "I use qwzxkvbnmplrt daily. It works.", option: `,"advisory":true`, wantCandidates: `[]`, wantAdvisory: true},
		{name: "still no opt-in", text: "I use qwzxkvbnmplrt daily. It works."},
		{name: "code span", text: "I use `qwzxkvbnmplrt` daily.", option: `,"advisory":true`},
		{name: "real deletion", text: "Yes , I agree.", option: `,"advisory":true`, wantCandidates: `[""]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"text":%q%s}`, tc.text, tc.option)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/correct", strings.NewReader(body)))
			require.Equal(t, http.StatusOK, recorder.Code)
			var result struct {
				Suggestions []map[string]json.RawMessage `json:"suggestions"`
			}
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &result))
			if tc.wantCandidates == "" {
				require.Empty(t, result.Suggestions)
				return
			}
			require.Len(t, result.Suggestions, 1)
			got := result.Suggestions[0]
			require.Equal(t, `""`, string(got["replacement"]))
			require.Equal(t, tc.wantCandidates, string(got["replacements"]))
			if !tc.wantAdvisory {
				require.NotContains(t, got, "applyable")
				return
			}
			require.Equal(t, "false", string(got["applyable"]))
			var id int64
			require.NoError(t, json.Unmarshal(got["id"], &id))
			require.Positive(t, id)
			counts, err := db.CountSignals(t.Context())
			require.NoError(t, err)
			require.Equal(t, correction.SignalCounts{TotalEdits: 1}, counts)
		})
	}
	require.Positive(t, svc.CacheMetrics().Sentence.Hits)
}

func TestHarperDeletionBesideNoCandidateAdvisory(t *testing.T) {
	h := harperffi.New()
	t.Cleanup(h.Close)
	db, err := store.Open(filepath.Join(t.TempDir(), "corrections.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	svc := correction.NewService(prompt.New(""), []correction.Corrector{h}, nil, db, "test", correction.EscalationPolicy{})
	handler := New(Config{}, svc).Handler()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/correct",
		strings.NewReader(`{"text":"Yes , I agree. I use qwzxkvbnmplrt daily.","advisory":true}`)))
	require.Equal(t, http.StatusOK, response.Code)
	var result struct {
		Suggestions []map[string]json.RawMessage `json:"suggestions"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	require.Len(t, result.Suggestions, 2)
	deletion, advisory := result.Suggestions[0], result.Suggestions[1]
	require.Equal(t, `""`, string(deletion["replacement"]))
	require.Equal(t, `[""]`, string(deletion["replacements"]))
	require.NotContains(t, deletion, "applyable")
	require.Equal(t, `""`, string(advisory["replacement"]))
	require.Equal(t, `[]`, string(advisory["replacements"]))
	require.Equal(t, "false", string(advisory["applyable"]))

	for _, edit := range []map[string]json.RawMessage{deletion, advisory} {
		response = httptest.NewRecorder()
		body := fmt.Sprintf(`{"id":%s,"signal":"accepted"}`, edit["id"])
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/signal", strings.NewReader(body)))
		require.Equal(t, http.StatusNoContent, response.Code)
		require.Empty(t, response.Body.String())
	}
	counts, err := db.CountSignals(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 2, counts.Accepted)
	examples, err := db.PersonalizationExamples(t.Context())
	require.NoError(t, err)
	require.Equal(t, []correction.EditPair{{Original: "Yes ,", Suggestion: "Yes,", Count: 1}}, examples.Accepted)
}
