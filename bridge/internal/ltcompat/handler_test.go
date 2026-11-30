package ltcompat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/stretchr/testify/require"
)

type fakeService struct{ result correction.Correction }

func (f *fakeService) Correct(context.Context, correction.Request) (correction.Correction, error) {
	return f.result, nil
}

func postCheck(t *testing.T, h http.Handler, form url.Values) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v2/check", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body map[string]any
	if rec.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	}
	return rec, body
}

func TestCheckHandlerMapsSuggestionsToLTMatches(t *testing.T) {
	text := "café has x"
	svc := &fakeService{result: correction.Correction{
		Original: text,
		Suggestions: []correction.Suggestion{{
			Span:         correction.Span{Start: 5, End: 8},
			Replacement:  "had",
			Replacements: []string{"had", "has had"},
			Model:        correction.ModelLLM,
		}},
	}}
	h := NewHandler(svc, "test-version")
	rec, body := postCheck(t, h, url.Values{"text": {text}, "language": {"en-US"}})
	require.Equal(t, http.StatusOK, rec.Code)

	sw := body["software"].(map[string]any)
	require.Equal(t, "GrammarForge", sw["name"])
	require.Equal(t, true, sw["premium"])

	matches := body["matches"].([]any)
	require.Len(t, matches, 1)
	m := matches[0].(map[string]any)
	require.EqualValues(t, 4, m["offset"], "offset must be UTF-16 units (é = 1 unit, not 2 bytes)")
	require.EqualValues(t, 3, m["length"])
	reps := m["replacements"].([]any)
	require.Len(t, reps, 2)
	require.Equal(t, "had", reps[0].(map[string]any)["value"])
	rule := m["rule"].(map[string]any)
	require.Equal(t, "GF_LLM", rule["id"])
	require.NotContains(t, rule, "subId")
	require.Equal(t, true, rule["isPremium"])
}

func TestCheckHandlerPreservesDeletionReplacement(t *testing.T) {
	const text = "I saw the the cat."
	svc := &fakeService{result: correction.Correction{
		Original: text,
		Suggestions: []correction.Suggestion{{
			Span:         correction.Span{Start: 10, End: 14},
			Replacements: []string{""},
			Model:        correction.ModelHarper,
			RuleID:       "RepeatedWords",
		}},
	}}
	rec, body := postCheck(t, NewHandler(svc, "v"), url.Values{"text": {text}, "language": {"en-US"}})
	require.Equal(t, http.StatusOK, rec.Code)
	matches := body["matches"].([]any)
	require.Len(t, matches, 1)
	match := matches[0].(map[string]any)
	require.EqualValues(t, 10, match["offset"])
	require.EqualValues(t, 4, match["length"])
	require.Equal(t, []any{map[string]any{"value": ""}}, match["replacements"])
	rule := match["rule"].(map[string]any)
	require.Equal(t, "GF_HARPER", rule["id"])
	require.Equal(t, "RepeatedWords", rule["subId"])
}

func TestCheckHandlerRejectsMissingTextAndDataParam(t *testing.T) {
	h := NewHandler(&fakeService{}, "v")
	rec, _ := postCheck(t, h, url.Values{"language": {"en-US"}})
	require.Equal(t, http.StatusBadRequest, rec.Code)
	rec, _ = postCheck(t, h, url.Values{"data": {`{"annotation":[]}`}, "language": {"en-US"}})
	require.Equal(t, http.StatusBadRequest, rec.Code, "annotated-data requests are unsupported")
}

func TestLanguagesEndpoint(t *testing.T) {
	h := NewHandler(&fakeService{}, "v")
	req := httptest.NewRequest(http.MethodGet, "/v2/languages", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var langs []map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &langs))
	require.NotEmpty(t, langs)
	require.Equal(t, "en-US", langs[0]["longCode"])
}

func TestCheckHandlerWidensZeroLengthInsertions(t *testing.T) {
	// Insertion: "He go home" -> "He goes home" is a zero-width span [5,5)
	// inserting "es" after "go". LT clients reject/mis-render length 0, so
	// the match must widen one rune left and fold the anchor into the
	// replacement (same applied result).
	text := "He go home"
	svc := &fakeService{result: correction.Correction{
		Original: text,
		Suggestions: []correction.Suggestion{{
			Span: correction.Span{Start: 5, End: 5}, Replacement: "es",
			Replacements: []string{"es"}, Model: correction.ModelLLM,
		}},
	}}
	h := NewHandler(svc, "v")
	rec, body := postCheck(t, h, url.Values{"text": {text}, "language": {"en-US"}})
	require.Equal(t, http.StatusOK, rec.Code)
	matches := body["matches"].([]any)
	require.Len(t, matches, 1)
	m := matches[0].(map[string]any)
	require.EqualValues(t, 4, m["offset"], "widened one unit left onto the anchor rune")
	require.EqualValues(t, 1, m["length"], "zero-length insertion must be widened for LT clients")
	reps := m["replacements"].([]any)
	require.Equal(t, "oes", reps[0].(map[string]any)["value"], "anchor char folded into the replacement")
}
