package correction_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/grammarforge/bridge/internal/prompt"
	"github.com/grammarforge/bridge/internal/restserver"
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
			restserver.New(restserver.Config{}, svc).Handler().ServeHTTP(recorder, request)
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
