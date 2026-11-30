package restserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/grammarforge/bridge/internal/prompt"
	"github.com/grammarforge/bridge/internal/store"
)

func TestPairedCapitalizationSSEOnlyPairsFinalSelection(t *testing.T) {
	t.Parallel()
	const text = "We left, they stayed."
	for _, tc := range []struct {
		name                                                    string
		harperCapitalizes, llmOverrides, capitalizationRejected bool
		wantFinal                                               []string
	}{
		{name: "selected", wantFinal: []string{". They"}},
		{name: "LLM replaces fast edits", llmOverrides: true},
		{name: "capitalization rejected", capitalizationRejected: true, wantFinal: []string{"."}},
		{name: "Harper also capitalizes", harperCapitalizes: true, wantFinal: []string{". They"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			harper := pairedStreamCorrector{
				{Span: correction.Span{Start: 7, End: 8}, Replacement: ".", Model: correction.ModelHarper, Confidence: .95},
			}
			capitalization := correction.Suggestion{Span: correction.Span{Start: 9, End: 13}, Replacement: "They", Model: correction.ModelGECToR, Confidence: .99}
			gector := pairedStreamCorrector{capitalization}
			if tc.harperCapitalizes {
				capitalization.Model = correction.ModelHarper
				harper = append(harper, capitalization)
			}
			var llm correction.LLMClient
			if tc.llmOverrides {
				llm = pairedStreamLLM(text)
			}
			store := pairedStreamStore{}
			svc := correction.NewService(prompt.New(""), []correction.Corrector{harper, gector}, llm, store,
				"test", correction.EscalationPolicy{EscalateOnFastEdit: tc.llmOverrides, MaxSentenceLen: 1000})
			svc.SetCapitalizationFix(true)
			svc.SetFastPathPairedCapitalization(true, .85)
			if tc.capitalizationRejected {
				suppressor := correction.NewRejectSuppressor(store, time.Hour)
				require.Eventually(t, func() bool {
					return suppressor.Suppressed(t.Context(), "they", "They")
				}, time.Second, 5*time.Millisecond)
				svc.SetRejectSuppressor(suppressor)
			}

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/correct/stream", strings.NewReader(`{"text":"`+text+`"}`))
			New(Config{}, svc).Handler().ServeHTTP(recorder, request)
			require.Equal(t, http.StatusOK, recorder.Code)
			require.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
			frames := strings.Split(strings.TrimSpace(recorder.Body.String()), "\n\n")
			require.Len(t, frames, 3)
			for i, frame := range frames {
				event, data, ok := strings.Cut(frame, "\ndata: ")
				require.True(t, ok)
				var response correction.Correction
				require.NoError(t, json.Unmarshal([]byte(data), &response))
				var replacements []string
				for _, suggestion := range response.Suggestions {
					replacements = append(replacements, suggestion.Replacement)
				}
				if i < 2 {
					require.Equal(t, "event: fast", event)
					require.Equal(t, []string{"."}, replacements, "preview frame %d", i)
				} else {
					require.Equal(t, "event: final", event)
					require.Equal(t, tc.wantFinal, replacements)
				}
			}
		})
	}
}

type pairedStreamCorrector []correction.Suggestion

func TestAdvisoryCorrectionRoutes(t *testing.T) {
	t.Parallel()
	spelling := correction.Suggestion{
		Span: correction.Span{Start: 0, End: 4}, Replacement: "tree", Replacements: []string{"tree", "book", "leaf"},
		Model: correction.ModelHarper, Category: correction.CategorySpelling, Confidence: .95,
	}
	for _, ranking := range []bool{false, true} {
		for _, route := range []string{"/correct", "/correct/stream"} {
			for _, advisoryFirst := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/ranking=%t/advisoryFirst=%t", route, ranking, advisoryFirst), func(t *testing.T) {
					svc := correction.NewService(prompt.New(""), []correction.Corrector{pairedStreamCorrector{spelling}}, nil,
						pairedStreamStore{}, "test", correction.EscalationPolicy{})
					svc.SetFastPathSpellingFilter(ranking)
					svc.SetSentenceCache(8)
					handler := serve(svc)
					for _, advisory := range []bool{advisoryFirst, !advisoryFirst, advisoryFirst, !advisoryFirst} {
						body := `{"text":"zzzz words. zzzz words."}`
						if advisory {
							body = `{"text":"zzzz words. zzzz words.","advisory":true}`
						}
						frames := advisoryTestFrames(t, handler, route, body)
						for frame, edits := range frames {
							for _, edit := range edits {
								require.Equal(t, json.RawMessage(`"tree"`), edit["replacement"])
								require.JSONEq(t, `["tree","book","leaf"]`, string(edit["replacements"]))
								if advisory {
									require.Equal(t, json.RawMessage(`false`), edit["applyable"])
								} else {
									require.NotContains(t, edit, "applyable")
								}
							}
							if frame == len(frames)-1 {
								require.Len(t, edits, 2)
								require.Equal(t, json.RawMessage(`1`), edits[0]["id"])
								require.JSONEq(t, `{"start":12,"end":16}`, string(edits[1]["span"]))
							} else {
								require.Len(t, edits, 1)
								require.NotContains(t, edits[0], "id")
							}
						}
					}
					require.Positive(t, svc.CacheMetrics().Sentence.Hits)
				})
			}
		}
	}
}

func TestAdvisoryYieldsToNormalEdit(t *testing.T) {
	t.Parallel()
	spelling := correction.Suggestion{
		Span: correction.Span{Start: 0, End: 4}, Replacement: "tree", Replacements: []string{"tree", "book"},
		Model: correction.ModelHarper, Category: correction.CategorySpelling, Confidence: .95,
	}
	for _, route := range []string{"/correct", "/correct/stream"} {
		t.Run(route, func(t *testing.T) {
			for _, span := range []correction.Span{{Start: 3, End: 5}, {Start: 4, End: 4}} {
				grammar := correction.Suggestion{Span: span, Replacement: "X", Model: correction.ModelHarper, Confidence: .9}
				svc := correction.NewService(prompt.New(""), []correction.Corrector{pairedStreamCorrector{spelling, grammar}}, nil,
					pairedStreamStore{}, "test", correction.EscalationPolicy{})
				for _, edits := range advisoryTestFrames(t, serve(svc), route, `{"text":"zzzz words.","advisory":true}`) {
					require.Len(t, edits, 1)
					require.Equal(t, json.RawMessage(`"X"`), edits[0]["replacement"])
					require.NotContains(t, edits[0], "applyable")
				}
			}
		})
	}
}

func TestAdvisoryYieldsToPairedCapitalization(t *testing.T) {
	t.Parallel()
	harper := pairedStreamCorrector{
		{Span: correction.Span{Start: 7, End: 8}, Replacement: ".", Model: correction.ModelHarper, Confidence: .95},
		{
			Span: correction.Span{Start: 9, End: 13}, Replacement: "tree", Replacements: []string{"tree", "thaw"},
			Model: correction.ModelHarper, Category: correction.CategorySpelling, Confidence: .95,
		},
	}
	gector := pairedStreamCorrector{
		{Span: correction.Span{Start: 9, End: 13}, Replacement: "They", Model: correction.ModelGECToR, Confidence: .99},
	}
	svc := correction.NewService(prompt.New(""), []correction.Corrector{harper, gector}, nil,
		pairedStreamStore{}, "test", correction.EscalationPolicy{})
	svc.SetCapitalizationFix(true)
	svc.SetFastPathPairedCapitalization(true, .85)
	svc.SetFastPathChatFilters(true)
	frames := advisoryTestFrames(t, serve(svc), "/correct/stream", `{"text":"We left, they stayed.","advisory":true}`)
	require.Len(t, frames, 3)
	for _, preview := range frames[:2] {
		require.Len(t, preview, 2)
		require.Equal(t, json.RawMessage(`false`), preview[1]["applyable"])
	}
	require.Len(t, frames[2], 1)
	require.Equal(t, json.RawMessage(`". They"`), frames[2][0]["replacement"])
	require.NotContains(t, frames[2][0], "applyable")
}

func TestAdvisoryCandidateCanReceiveAcceptedSignal(t *testing.T) {
	t.Parallel()
	db, err := store.Open(filepath.Join(t.TempDir(), "corrections.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	harper := pairedStreamCorrector{{
		Span: correction.Span{Start: 0, End: 4}, Replacement: "tree", Replacements: []string{"tree", "book"},
		Model: correction.ModelHarper, Category: correction.CategorySpelling, Confidence: .95,
	}}
	svc := correction.NewService(prompt.New(""), []correction.Corrector{harper}, nil,
		db, "test", correction.EscalationPolicy{})
	handler := serve(svc)
	frames := advisoryTestFrames(t, handler, "/correct", `{"text":"zzzz words.","advisory":true}`)
	require.Len(t, frames[0], 1)
	require.Equal(t, json.RawMessage(`false`), frames[0][0]["applyable"])
	var id int64
	require.NoError(t, json.Unmarshal(frames[0][0]["id"], &id))
	require.Positive(t, id)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/signal",
		strings.NewReader(fmt.Sprintf(`{"id":%d,"signal":"accepted"}`, id))))
	require.Equal(t, http.StatusNoContent, recorder.Code)
	counts, err := db.CountSignals(t.Context())
	require.NoError(t, err)
	require.Equal(t, correction.SignalCounts{TotalEdits: 1, Accepted: 1}, counts)
}

func advisoryTestFrames(t *testing.T, handler http.Handler, route, body string) [][]map[string]json.RawMessage {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, route, strings.NewReader(body)))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var bodies []string
	if route == "/correct/stream" {
		for _, frame := range strings.Split(strings.TrimSpace(recorder.Body.String()), "\n\n") {
			_, data, ok := strings.Cut(frame, "\ndata: ")
			require.True(t, ok)
			bodies = append(bodies, data)
		}
		require.GreaterOrEqual(t, len(bodies), 2)
	} else {
		bodies = []string{recorder.Body.String()}
	}
	var frames [][]map[string]json.RawMessage
	for _, body := range bodies {
		var payload struct {
			Suggestions []map[string]json.RawMessage `json:"suggestions"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &payload))
		frames = append(frames, payload.Suggestions)
	}
	return frames
}

func (c pairedStreamCorrector) Name() correction.Model { return c[0].Model }

func (c pairedStreamCorrector) Correct(context.Context, correction.Request) ([]correction.Suggestion, error) {
	return append([]correction.Suggestion(nil), c...), nil
}

type pairedStreamLLM string

func (l pairedStreamLLM) Complete(context.Context, correction.Prompt) (string, error) {
	return string(l), nil
}

type pairedStreamStore struct{ correction.Store }

func (pairedStreamStore) LogCorrection(context.Context, correction.Event) (int64, []int64, error) {
	return 1, []int64{1}, nil
}

func (pairedStreamStore) PersonalizationExamples(context.Context) (correction.PersonalizationData, error) {
	return correction.PersonalizationData{
		Rejected: []correction.EditPair{{Original: "they", Suggestion: "They", Count: 3}},
	}, nil
}
