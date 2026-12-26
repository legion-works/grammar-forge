package correction

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestServicePairedCapitalizationRules(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, boundary, want string
		confidence                 float64
		model                      Model
		paired                     bool
	}{
		{"comma to period", "We left, they stayed.", ".", "We left. They stayed.", .85, ModelGECToR, true},
		{"no boundary", "We left, they stayed.", "", "We left, they stayed.", .99, ModelGECToR, false},
		{"semicolon is not a sentence end", "We left, they stayed.", ";", "We left; they stayed.", .99, ModelGECToR, false},
		{"below threshold", "We left, they stayed.", ".", "We left. they stayed.", .849, ModelGECToR, false},
		{"Harper repair unchanged", "We left, they stayed.", ".", "We left. they stayed.", .99, ModelHarper, false},
		{"original sentence start unchanged", "We left. they stayed.", "", "We left. They stayed.", .1, ModelGECToR, false},
		{"multibyte prefix", "Café closed, they stayed.", ".", "Café closed. They stayed.", .99, ModelGECToR, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := tc.text
			svc := newPairedCapitalizationTestService(tc.boundary, tc.model, tc.confidence)
			svc.SetFastPathPairedCapitalization(true, .85)
			var preview Correction
			got, err := svc.CorrectStaged(t.Context(), Request{Text: text}, func(frame Correction) { preview = frame })
			require.NoError(t, err)
			require.Equal(t, tc.want, applyAll(text, got.Suggestions))
			if tc.model == ModelGECToR {
				wantPreview := tc.want
				if tc.paired {
					wantPreview = strings.Replace(wantPreview, ". They", ". they", 1)
				}
				require.Equal(t, wantPreview, applyAll(text, preview.Suggestions))
			}
			if tc.paired {
				require.Len(t, got.Suggestions, 1)
				joint := got.Suggestions[0]
				require.NoError(t, joint.Span.ValidateText(text))
				require.Equal(t, ", they", text[joint.Span.Start:joint.Span.End])
				require.Equal(t, ". They", joint.Replacement)
				require.Equal(t, []string{". They"}, joint.Replacements)
				require.Equal(t, ModelHarper, joint.Model)
				require.Equal(t, "GF_PAIRED_CAPITALIZATION", joint.RuleID)
				require.Equal(t, CategoryPunctuation, joint.Category)
				require.Equal(t, .8, joint.Confidence)
			}
		})
	}
}

func newPairedCapitalizationTestService(boundary string, capModel Model, confidence float64) *Service {
	svc := NewService(fakePB{}, []Corrector{
		pairedCapitalizationTestCorrector{model: ModelHarper, target: ",", replacement: boundary, category: CategoryPunctuation, confidence: .8},
		pairedCapitalizationTestCorrector{model: capModel, target: "they", replacement: "They", confidence: confidence},
	}, nil, &fakeStore{}, "model", fastPolicy())
	svc.SetCapitalizationFix(true)
	return svc
}

type pairedCapitalizationTestCorrector struct {
	model                         Model
	target, replacement, category string
	confidence                    float64
}

func (c pairedCapitalizationTestCorrector) Name() Model { return c.model }

func (c pairedCapitalizationTestCorrector) Correct(_ context.Context, req Request) ([]Suggestion, error) {
	start := strings.Index(req.Text, c.target)
	if start < 0 || c.replacement == "" {
		return nil, nil
	}
	return []Suggestion{{
		Span: Span{start, start + len(c.target)}, Replacement: c.replacement,
		Replacements: []string{c.replacement, ";"}, Model: c.model, Category: c.category, Confidence: c.confidence,
	}}, nil
}

func TestServicePairedCapitalizationFlagAndStreaming(t *testing.T) {
	t.Parallel()
	const text = "We left, they stayed."
	for _, mode := range []string{"default", "off", "on"} {
		t.Run(mode, func(t *testing.T) {
			svc := newPairedCapitalizationTestService(".", ModelGECToR, .9)
			if mode != "default" {
				svc.SetFastPathPairedCapitalization(mode == "on", .85)
			}
			svc.SetFastPathChatFilters(true)
			var previews []Correction
			res, err := svc.CorrectStaged(t.Context(), Request{Text: text}, func(preview Correction) {
				previews = append(previews, preview)
			})
			require.NoError(t, err)
			require.Len(t, previews, 2)
			require.Len(t, previews[0].Suggestions, 1)
			require.Equal(t, ".", previews[0].Suggestions[0].Replacement)
			require.Len(t, res.Suggestions, 1)
			if mode == "on" {
				require.Len(t, previews[1].Suggestions, 1)
				require.Equal(t, ".", previews[1].Suggestions[0].Replacement)
				require.Equal(t, ". They", res.Suggestions[0].Replacement)
				return
			}
			require.Equal(t, ".", res.Suggestions[0].Replacement)
			require.Len(t, previews[1].Suggestions, 2)
			require.Equal(t, "They", previews[1].Suggestions[1].Replacement)
		})
	}
}

func TestPairedCapitalizationOffMatchesPreFeatureWire(t *testing.T) {
	t.Parallel()
	// The fixture is from 49373bf^, before paired capitalization.
	fixture, err := os.ReadFile("testdata/paired-capitalization-off.golden")
	require.NoError(t, err)
	const rebased = "Another café opened. We left, they stayed."
	texts := []string{
		"", "Already fine.", "We left, they stayed.", "Morning. We left, they stayed.",
		rebased, "I left,\tthey stayed.", "I left,\nthey stayed.",
	}
	want := strings.Split(strings.TrimSuffix(string(fixture), "\n"), "\n")
	require.Len(t, want, len(texts))
	for _, mode := range []string{"default", "off"} {
		t.Run(mode, func(t *testing.T) {
			svc := NewService(fakePB{}, []Corrector{
				pairedWireCorrector{ModelHarper, ",", "."}, pairedWireCorrector{ModelGECToR, "they", "They"},
			}, nil, &fakeStore{}, "model", fastPolicy())
			if mode == "off" {
				svc.SetFastPathPairedCapitalization(false, .85)
			}
			svc.SetCapitalizationFix(true)
			svc.SetFastPathChatFilters(true)
			svc.SetSentenceCache(8)
			for i, text := range texts {
				beforeHits, _ := svc.sentenceCache.stats()
				var frames []Correction
				res, err := svc.CorrectStaged(t.Context(), Request{Text: text}, func(preview Correction) { frames = append(frames, preview) })
				require.NoError(t, err)
				wire, err := json.Marshal(append(frames, res))
				require.NoError(t, err)
				require.Equal(t, want[i], string(wire), "text %q", text)
				if text == rebased {
					hits, _ := svc.sentenceCache.stats()
					require.Greater(t, hits, beforeHits)
				}
			}
		})
	}
}

type pairedWireCorrector struct {
	model               Model
	target, replacement string
}

func (c pairedWireCorrector) Name() Model { return c.model }

func (c pairedWireCorrector) Correct(_ context.Context, req Request) ([]Suggestion, error) {
	start := strings.Index(req.Text, c.target)
	if start < 0 {
		return nil, nil
	}
	return []Suggestion{{
		Span: Span{start, start + len(c.target)}, Model: c.model, Confidence: .9,
		Replacement: c.replacement, Replacements: []string{c.replacement}, Message: "Fixture",
	}}, nil
}

func TestServicePairedCapitalizationRebasesCachedCandidates(t *testing.T) {
	t.Parallel()
	svc := newPairedCapitalizationTestService(".", ModelGECToR, .99)
	svc.SetFastPathPairedCapitalization(true, .85)
	svc.SetSentenceCache(8)
	for _, prefix := range []string{"Morning. ", "Another café opened. "} {
		text := prefix + "We left, they stayed."
		result, err := svc.Correct(t.Context(), Request{Text: text})
		require.NoError(t, err)
		require.Len(t, result.Suggestions, 1)
		sg := result.Suggestions[0]
		require.NoError(t, sg.Span.ValidateText(text))
		require.Equal(t, ", they", text[sg.Span.Start:sg.Span.End])
		require.Equal(t, prefix+"We left. They stayed.", applyAll(text, result.Suggestions))
	}
	hits, _ := svc.sentenceCache.stats()
	require.Positive(t, hits)
}

func TestPairedCapitalizationSuppressedAfterRejectRefresh(t *testing.T) {
	t.Parallel()
	const text = "We left, they stayed."
	const original, replacement = "left, they", "left. They"
	svc := newPairedCapitalizationTestService(".", ModelGECToR, .99)
	svc.SetFastPathPairedCapitalization(true, .85)
	store := &fakeSuppressionStore{fakeStore: &fakeStore{}}
	svc.store = store
	suppressor := NewRejectSuppressor(store, time.Hour)
	svc.SetRejectSuppressor(suppressor)
	ctx := t.Context()
	for range 3 {
		result, err := svc.Correct(ctx, Request{Text: text})
		require.NoError(t, err)
		require.Len(t, result.Suggestions, 1)
		joint := result.Suggestions[0]
		require.Equal(t, ". They", joint.Replacement)
		require.Positive(t, joint.ID)
		require.Equal(t, ", they", store.lastEvent.Edits[0].Original)
		require.Equal(t, ". They", store.lastEvent.Edits[0].Replacement)
		require.NoError(t, svc.Signal(ctx, joint.ID, SignalRejected, nil))
		require.Equal(t, joint.ID, store.lastID)
		require.Equal(t, SignalRejected, store.lastSignal)
	}
	require.Eventually(t, func() bool {
		suppressor.mu.Lock()
		defer suppressor.mu.Unlock()
		return suppressor.built && !suppressor.refreshing
	}, time.Second, 5*time.Millisecond)
	suppressor.mu.Lock()
	store.data.Rejected = []EditPair{{Original: original, Suggestion: replacement, Count: 3}}
	suppressor.builtAt = time.Time{}
	suppressor.mu.Unlock()
	require.False(t, suppressor.Suppressed(ctx, original, replacement))
	require.Eventually(t, func() bool {
		return suppressor.Suppressed(ctx, original, replacement)
	}, time.Second, 5*time.Millisecond)
	require.EqualValues(t, 2, store.calls.Load())

	result, err := svc.Correct(ctx, Request{Text: text})
	require.NoError(t, err)
	require.Len(t, result.Suggestions, 1)
	require.Equal(t, "We left. they stayed.", applyAll(text, result.Suggestions))
}

func TestPairedCapitalizationUsesEditedDelimiter(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, replacement string
		width                   int
		wantPair                bool
	}{
		{"insert after word", "Café closed they stayed.", ".", 0, true},
		{"insert after comma", "Café closed, they stayed.", ".", 0, false},
		{"append period to comma", "Café closed, they stayed.", ",.", 1, false},
		{"replace comma", "Café closed, they stayed.", ".", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pos := strings.Index(tc.text, " they")
			punctuation := Suggestion{Span: Span{pos - tc.width, pos}, Replacement: tc.replacement, Model: ModelGECToR, Confidence: .99}
			capitalization := Suggestion{Span: Span{pos + 1, pos + 5}, Replacement: "They", Model: ModelGECToR, Confidence: .99}
			svc := NewService(fakePB{}, []Corrector{
				fakeCorrector{name: string(ModelGECToR), sugs: []Suggestion{punctuation, capitalization}},
			}, nil, &fakeStore{}, "model", fastPolicy())
			svc.SetCapitalizationFix(true)
			svc.SetFastPathPairedCapitalization(true, .85)
			result, err := svc.Correct(t.Context(), Request{Text: tc.text})
			require.NoError(t, err)
			require.Len(t, result.Suggestions, 1)
			got := result.Suggestions[0]
			require.NoError(t, got.Span.ValidateText(tc.text))
			if tc.wantPair {
				require.Equal(t, "Café closed. They stayed.", applyAll(tc.text, result.Suggestions))
			} else {
				require.Equal(t, punctuation.Span, got.Span)
				require.Equal(t, punctuation.Replacement, got.Replacement)
			}
		})
	}
}

type sentenceEdit struct {
	original, replacement string
	confidence            float64
}

// sentenceEditCorrector gives spans relative to the sentence that it gets.
type sentenceEditCorrector []sentenceEdit

func (sentenceEditCorrector) Name() Model { return ModelGECToR }

func (c sentenceEditCorrector) Correct(_ context.Context, req Request) ([]Suggestion, error) {
	var suggestions []Suggestion
	for _, e := range c {
		if start := strings.Index(req.Text, e.original); start >= 0 {
			suggestions = append(suggestions, Suggestion{
				Span: Span{start, start + len(e.original)}, Replacement: e.replacement,
				Model: ModelGECToR, RuleID: "GECTOR_REPLACE", Confidence: e.confidence,
			})
		}
	}
	return suggestions, nil
}

func TestMidSentenceCapitalLetterNeedsTheFullStop(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text    string
		edits         sentenceEditCorrector
		want, preview string
	}{
		{
			"terse filter removes the full stop", "I found the bug, it's in the date parser",
			sentenceEditCorrector{{",", ".", .89}, {"it's", "It's", .85}},
			"I found the bug, it's in the date parser", "I found the bug, it's in the date parser",
		},
		{
			"confidence filter removes the full stop", "They left, we’ll stay.",
			sentenceEditCorrector{{",", ".", .6}, {"we’ll", "We’ll", .9}},
			"They left, we’ll stay.", "They left, we’ll stay.",
		},
		{
			"negative contraction", "They left, can't you see?",
			sentenceEditCorrector{{",", ".", .6}, {"can't", "Can't", .9}},
			"They left, can't you see?", "They left, can't you see?",
		},
		{
			"usual first word", "The disk is full, now it stops.",
			sentenceEditCorrector{{",", ".", .6}, {"now", "Now", .9}},
			"The disk is full, now it stops.", "The disk is full, now it stops.",
		},
		{
			"full stop stays", "The disk is full, that's bad.",
			sentenceEditCorrector{{",", ".", .9}, {"that's", "That's", .9}},
			"The disk is full. That's bad.", "The disk is full. that's bad.",
		},
		{
			"pronoun I", "He called, i stayed.",
			sentenceEditCorrector{{",", ".", .6}, {"i", "I", .9}},
			"He called, I stayed.", "He called, I stayed.",
		},
		{
			"contraction of I", "He called, i'm here.",
			sentenceEditCorrector{{",", ".", .6}, {"i'm", "I'm", .9}},
			"He called, I'm here.", "He called, I'm here.",
		},
		{
			"name after the removed full stop", "I asked, anna answered.",
			sentenceEditCorrector{{",", ".", .6}, {"anna", "Anna", .9}},
			"I asked, Anna answered.", "I asked, Anna answered.",
		},
		{
			"start with a quotation mark", "“it's ready,” she said.",
			sentenceEditCorrector{{"it's", "It's", .9}},
			"“It's ready,” she said.", "“It's ready,” she said.",
		},
		{
			"quotation in a sentence", "They call “the disk” full.",
			sentenceEditCorrector{{"the", "The", .9}},
			"They call “the disk” full.", "They call “the disk” full.",
		},
		{
			"start of the second sentence", "The disk is full. it's bad.",
			sentenceEditCorrector{{"it's", "It's", .9}},
			"The disk is full. It's bad.", "The disk is full. It's bad.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(fakePB{}, []Corrector{tc.edits}, nil, &fakeStore{}, "m", fastPolicy())
			svc.SetSentenceCache(8)
			svc.SetCapitalizationFix(true)
			svc.SetFastPathPairedCapitalization(true, .85)
			svc.SetFastPathTerseChatFilter(true)
			svc.SetGECToRMinConfidence(.7)
			for _, run := range []string{"first run", "cached sentences"} {
				var preview Correction
				got, err := svc.CorrectStaged(t.Context(), Request{Text: tc.text}, func(frame Correction) { preview = frame })
				require.NoError(t, err)
				require.Equal(t, tc.want, applyAll(tc.text, got.Suggestions), run)
				require.Equal(t, tc.preview, applyAll(tc.text, preview.Suggestions), run)
			}
		})
	}
}
