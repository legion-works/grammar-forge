package restserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/grammarforge/bridge/internal/correction"
)

type chatFilterPrompt struct{ correction.PromptBuilder }

func (chatFilterPrompt) Build(correction.Request) correction.Prompt { return correction.Prompt{} }

type chatFilterStore struct{ correction.Store }

func (chatFilterStore) LogCorrection(context.Context, correction.Event) (int64, []int64, error) {
	return 1, []int64{1}, nil
}

type chatFilterCorrector struct{ suggestion correction.Suggestion }

func (c chatFilterCorrector) Name() correction.Model { return c.suggestion.Model }

func (c chatFilterCorrector) Correct(context.Context, correction.Request) ([]correction.Suggestion, error) {
	return []correction.Suggestion{c.suggestion}, nil
}

func TestChatFilterSSEPreservesEligibleTwin(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text, target, replacement string
		keep                      bool
	}{
		{"i can pick it up", "i", "I", false},
		{"taipei looks great tonight", "taipei", "Taipei", false},
		{"I said taipei looks great", "taipei", "Taipei", true},
		{"i can pick it up。", "i", "I", true},
		{"i said “no.”", "i", "I", true},
		{"That was _definately_ me.", "definately", "definitely", true}, //nolint:misspell // intentional fixture
	} {
		t.Run(tc.text, func(t *testing.T) {
			start := strings.Index(tc.text, tc.target)
			span := correction.Span{Start: start, End: start + len(tc.target)}
			harper := correction.Suggestion{Span: span, Replacement: tc.replacement, Model: correction.ModelHarper, Confidence: .95}
			gector := correction.Suggestion{Span: span, Replacement: tc.replacement, Model: correction.ModelGECToR, Confidence: .98}
			if strings.HasPrefix(tc.text, "That was _") {
				gector.Span.Start--
			}
			svc := correction.NewService(chatFilterPrompt{}, []correction.Corrector{chatFilterCorrector{harper}, chatFilterCorrector{gector}}, nil, chatFilterStore{}, "test", correction.EscalationPolicy{})
			svc.SetFastPathChatFilters(true)
			body, err := json.Marshal(map[string]string{"text": tc.text})
			require.NoError(t, err)
			recorder := httptest.NewRecorder()
			New(Config{}, svc).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/correct/stream", strings.NewReader(string(body))))
			require.Equal(t, http.StatusOK, recorder.Code)
			frames := strings.Split(strings.TrimSpace(recorder.Body.String()), "\n\n")
			require.Len(t, frames, 3)
			for i, frame := range frames {
				event, data, ok := strings.Cut(frame, "\ndata: ")
				require.True(t, ok)
				wantEvent := "event: fast"
				wantModel := correction.ModelGECToR
				if gector.Span != harper.Span {
					wantModel = correction.ModelHarper
				}
				switch i {
				case 0:
					wantModel = correction.ModelHarper
				case 2:
					wantEvent = "event: final"
				}
				require.Equal(t, wantEvent, event)
				var response correction.Correction
				require.NoError(t, json.Unmarshal([]byte(data), &response))
				if !tc.keep {
					require.Empty(t, response.Suggestions)
					continue
				}
				require.Len(t, response.Suggestions, 1)
				require.Equal(t, tc.replacement, response.Suggestions[0].Replacement)
				require.Equal(t, wantModel, response.Suggestions[0].Model)
			}
		})
	}
}
