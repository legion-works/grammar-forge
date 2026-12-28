package correction

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

// spellingNoiseCorrector flags the first occurrence of a word, so that spans follow the sentence that the pipeline sends.
// An empty word gives an insertion at the end of the sentence.
type spellingNoiseCorrector struct {
	word        string
	rule        string
	model       Model
	noCandidate bool
	confidence  float64  // 0 gives .95
	fixes       []string // empty gives "fixed"
}

func (c spellingNoiseCorrector) Name() Model { return c.model }

func (c spellingNoiseCorrector) Correct(_ context.Context, request Request) ([]Suggestion, error) {
	start := strings.Index(request.Text, c.word)
	if start < 0 {
		return nil, nil
	}
	if c.word == "" {
		start = len(request.Text)
	}
	suggestion := Suggestion{
		Span: Span{Start: start, End: start + len(c.word)}, NoCandidate: c.noCandidate,
		Model: c.model, RuleID: c.rule, Category: CategorySpelling, Confidence: .95,
	}
	if !c.noCandidate {
		suggestion.Replacement = "fixed"
	}
	if len(c.fixes) > 0 {
		suggestion.Replacement, suggestion.Replacements = c.fixes[0], c.fixes
	}
	if c.confidence != 0 {
		suggestion.Confidence = c.confidence
	}
	return []Suggestion{suggestion}, nil
}

func (spellingNoiseCorrector) HasLongerWord(prefix string) bool {
	word := strings.ToLower(prefix)
	for _, known := range []string{"tomorrow", "élan", "florpish", "wouldn't", "wouldn’t", "off", "it's"} {
		if len(word) < len(known) && strings.HasPrefix(known, word) {
			return true
		}
	}
	return false
}

func newSpellingNoiseService(word string) (*Service, *fakeStore) {
	st := &fakeStore{}
	corrector := spellingNoiseCorrector{word: word, rule: "SpellCheck", model: ModelHarper}
	return NewService(fakePB{}, []Corrector{corrector}, nil, st, "m", fastPolicy()), st
}

// requireStagedSuggestions checks the last preview and the final response.
func requireStagedSuggestions(t *testing.T, svc *Service, request Request, want int) {
	t.Helper()
	var previews []Correction
	final, err := svc.CorrectStaged(t.Context(), request, func(preview Correction) {
		previews = append(previews, preview)
	})
	require.NoError(t, err)
	require.NotEmpty(t, previews)
	preview := previews[len(previews)-1]
	require.Len(t, preview.Suggestions, want, "preview of %q", request.Text)
	require.Len(t, final.Suggestions, want, "final response for %q", request.Text)
	require.Equal(t, final.Score, preview.Score)
}

func TestFastPathSkipUnfinishedWord(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, word string
		drop             bool
	}{
		{"unfinished", "I will see you tomorr", "tomorr", true},
		{"only word", "tomorr", "tomorr", true},
		{"upper case", "SEE YOU TOMORR", "TOMORR", true},
		{"title case", "Tomorr", "Tomorr", true},
		{"multi-byte text before", "Café — naïve 👋 tomorr", "tomorr", true},
		{"multi-byte word", "with él", "él", true},
		{"typo that is not a prefix", "I will see you tomorow", "tomorow", false},
		{"complete word only", "I will see you tomorrow", "tomorrow", false},
		{"space after", "I will see you tomorr ", "tomorr", false},
		{"newline after", "I will see you tomorr\n", "tomorr", false},
		{"full stop after", "I will see you tomorr.", "tomorr", false},
		{"not the last word", "tomorr is fine", "tomorr", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, enabled := range []bool{false, true} {
				svc, _ := newSpellingNoiseService(tc.word)
				svc.SetFastPathSkipUnfinishedWord(enabled)
				want := 1
				if enabled && tc.drop {
					want = 0
				}
				requireStagedSuggestions(t, svc, Request{Text: tc.text}, want)
			}
		})
	}
}

func TestFastPathSkipUnfinishedWordHidesGECToREdits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, original, rule string
		drop                       bool
	}{
		{"last word", "see you tomorr", "tomorr", "GECTOR_REPLACE", true},
		{"two words", "see you tomorr", "you tomorr", "GECTOR_APPEND", true},
		{"middle of the word", "see you tomorr", "morr", "GECTOR_TRANSFORM_CASE_CAPITAL", true},
		{"deletion", "see you tomorr", " tomorr", "GECTOR_DELETE", true},
		{"insertion at the end", "see you tomorr", "", "GECTOR_APPEND", true},
		{"upper case", "SEE YOU TOMORR", "TOMORR", "GECTOR_REPLACE", true},
		{"apostrophe", "I wouldn'", "wouldn'", "GECTOR_REPLACE", true},
		{"apostrophe before the span", "I wouldn'", "'", "GECTOR_DELETE", true},
		{"typographic apostrophe", "I wouldn’", "I wouldn’", "GECTOR_REPLACE", true},
		{"apostrophe after a plural possessive", "The boys' dog wouldn'", "wouldn'", "GECTOR_REPLACE", true},
		{"apostrophe after a closed quotation", "I said 'no' but I wouldn'", "wouldn'", "GECTOR_REPLACE", true},
		{"typographic quotation mark before the word", "say ‘tomorr", "tomorr", "GECTOR_REPLACE", true},
		{"quotation mark before the word", "say 'tomorr", "tomorr", "GECTOR_REPLACE", true},
		{"multi-byte word", "Café — with él", "él", "GECTOR_REPLACE", true},

		{"earlier word", "see you tomorr", "see", "GECTOR_REPLACE", false},
		{"space before the last word", "see you tomorr", "you ", "GECTOR_REPLACE", false},
		{"complete word only", "see you tomorrow", "tomorrow", "GECTOR_REPLACE", false},
		{"typo that is not a prefix", "see you tomorow", "tomorow", "GECTOR_REPLACE", false},
		{"space after", "see you tomorr ", "tomorr", "GECTOR_REPLACE", false},
		{"space after in the span", "see you tomorr ", "tomorr ", "GECTOR_REPLACE", false},
		{"full stop after", "see you tomorr.", "tomorr", "GECTOR_REPLACE", false},
		{"full stop after in the span", "see you tomorr.", "tomorr.", "GECTOR_REPLACE", false},
		{"closed quotation marks", "I wrote 'wouldn'", "wouldn'", "GECTOR_REPLACE", false},
		{"closed quotation marks in the span", "I wrote 'wouldn'", "'wouldn'", "GECTOR_REPLACE", false},
		{"closed typographic quotation marks", "I wrote ‘wouldn’", "wouldn’", "GECTOR_REPLACE", false},
		{"closed quotation of two words", "I wrote 'she wouldn'", "wouldn'", "GECTOR_REPLACE", false},
		{"closed quotation of three words", "He said 'I think it'", "it'", "GECTOR_REPLACE", false},
		{"closed quotation in parentheses", "(‘she wouldn’", "wouldn’", "GECTOR_REPLACE", false},
		{"insertion after a space", "see you tomorr ", "", "GECTOR_APPEND", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, enabled := range []bool{false, true} {
				for _, advisory := range []bool{false, true} {
					corrector := spellingNoiseCorrector{word: tc.original, rule: tc.rule, model: ModelGECToR}
					svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
					svc.SetFastPathSkipUnfinishedWord(enabled)
					want := 1
					if enabled && tc.drop {
						want = 0
					}
					requireStagedSuggestions(t, svc, Request{Text: tc.text, Advisory: advisory}, want)
				}
			}
		})
	}
}

func TestFastPathSkipNonProseSpelling(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, word string
		drop             bool
	}{
		{"digit", "use wrod2 here", "wrod2", true},
		{"underscore", "use wrod_wrod here", "wrod_wrod", true},
		{"camel case", "use wrodWrod here", "wrodWrod", true},
		{"multi-byte camel case", "use éÀb here", "éÀb", true},
		{"slash before", "see /wrod here", "wrod", true},
		{"backslash before", `see \wrod here`, "wrod", true},
		{"at sign before", "see @wrod here", "wrod", true},
		{"number sign before", "see #wrod here", "wrod", true},
		{"equals sign before", "see a=wrod here", "wrod", true},
		{"tilde before", "see ~wrod here", "wrod", true},
		{"dollar sign before", "see $wrod here", "wrod", true},
		{"underscore before", "see _wrod here", "wrod", true},
		{"short flag", "run -wrod here", "wrod", true},
		{"long flag", "run --wrod here", "wrod", true},
		{"flag at start", "--wrod here", "wrod", true},
		{"flag after newline", "run\n-wrod here", "wrod", true},
		{"full stop joins", "see foo.wrod here", "wrod", true},
		{"missing space after full stop", "This is the end.Nxet one", "Nxet", true},
		{"colon joins", "see name:wrod here", "wrod", true},
		{"multi-byte before colon", "see é:wrod here", "wrod", true},
		{"dotfile", "see .wrod here", "wrod", true},
		{"dotfile at start", ".wrod here", "wrod", true},
		{"slash after", "see wrod/ here", "wrod", true},
		{"backslash after", `see wrod\ here`, "wrod", true},
		{"underscore after", "see wrod_ here", "wrod", true},
		{"equals sign after", "see wrod= here", "wrod", true},
		{"parenthesis after", "see wrod() here", "wrod", true},
		{"parenthesis and argument after", "see wrod(x) here", "wrod", true},
		{"parenthesis and longer argument after", "see wrod(size) here", "wrod", true},
		{"bracket after", "see wrod[0] here", "wrod", true},
		{"at sign after", "see wrod@host here", "wrod", true},
		{"full stop and letter after", "see wrod.com here", "wrod", true},
		{"full stop and multi-byte letter after", "see wrod.é here", "wrod", true},
		{"colon and digit after", "see wrod:80 here", "wrod", true},

		{"plain", "see wrod here", "wrod", false},
		{"multi-byte text before", "Café — naïve 👋 wrod here", "wrod", false},
		{"upper case", "see WROD here", "WROD", false},
		{"title case", "see Wrod here", "Wrod", false},
		{"hyphen between words", "please re-chek it", "chek", false},
		{"hyphen after", "a chekc-in desk", "chekc", false},
		{"double hyphen between words", "this--wrod here", "wrod", false},
		{"three hyphens", "see ---wrod here", "wrod", false},
		{"list item", "- wrod here", "wrod", false},
		{"full stop ends sentence", "see wrod. Then go", "wrod", false},
		{"full stop at end", "see wrod.", "wrod", false},
		{"colon and space after", "see wrod: here", "wrod", false},
		{"colon after space", "see :wrod here", "wrod", false},
		{"colon at start", ":wrod here", "wrod", false},
		{"parenthesis before", "see (wrod) here", "wrod", false},
		{"spaced parenthesis after", "see wrod (here)", "wrod", false},
		{"optional plural", "send the wrod(s) by Friday", "wrod", false},
		{"optional plural with es", "Please send the wrod(es) by Friday.", "wrod", false},
		{"optional plural in upper case", "SEND THE WROD(ES)", "WROD", false},
		{"quotation marks", `see "wrod" here`, "wrod", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, enabled := range []bool{false, true} {
				svc, _ := newSpellingNoiseService(tc.word)
				svc.SetFastPathSkipNonProseSpelling(enabled)
				want := 1
				if enabled && tc.drop {
					want = 0
				}
				requireStagedSuggestions(t, svc, Request{Text: tc.text}, want)
			}
		})
	}
}

func TestSpellingNoiseRulesAreIndependent(t *testing.T) {
	t.Parallel()
	svc, _ := newSpellingNoiseService("tomorr")
	svc.SetFastPathSkipNonProseSpelling(true)
	requireStagedSuggestions(t, svc, Request{Text: "see you tomorr"}, 1)

	svc, _ = newSpellingNoiseService("wrod")
	svc.SetFastPathSkipUnfinishedWord(true)
	requireStagedSuggestions(t, svc, Request{Text: "see /wrod here"}, 1)
}

func TestSpellingNoiseFiltersApplyToAdvisories(t *testing.T) {
	t.Parallel()
	corrector := spellingNoiseCorrector{word: "tomorr", rule: "SpellCheck", model: ModelHarper, noCandidate: true}
	st := &fakeStore{}
	svc := NewService(fakePB{}, []Corrector{corrector}, nil, st, "m", fastPolicy())
	requireStagedSuggestions(t, svc, Request{Text: "see you tomorr", Advisory: true}, 1)
	require.EqualValues(t, 1, st.count)

	svc.SetFastPathSkipUnfinishedWord(true)
	requireStagedSuggestions(t, svc, Request{Text: "see you tomorr", Advisory: true}, 0)
	require.EqualValues(t, 1, st.count, "a hidden suggestion must not be logged")
	requireStagedSuggestions(t, svc, Request{Text: "see /tomorr here", Advisory: true}, 1)

	svc.SetFastPathSkipNonProseSpelling(true)
	requireStagedSuggestions(t, svc, Request{Text: "see /tomorr here", Advisory: true}, 0)
}

func TestSpellingNoiseFiltersKeepOtherRules(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		corrector spellingNoiseCorrector
		texts     []string
	}{
		{
			spellingNoiseCorrector{word: "tomorr", rule: "OtherRule", model: ModelHarper},
			[]string{"see you tomorr", "see you /tomorr"},
		},
		{
			spellingNoiseCorrector{word: "tomorr", rule: "GECTOR_REPLACE", model: ModelGECToR},
			[]string{"see /tomorr here", "see tomorr_ here"},
		},
	} {
		svc := NewService(fakePB{}, []Corrector{tc.corrector}, nil, &fakeStore{}, "m", fastPolicy())
		svc.SetFastPathSkipUnfinishedWord(true)
		svc.SetFastPathSkipNonProseSpelling(true)
		for _, text := range tc.texts {
			requireStagedSuggestions(t, svc, Request{Text: text}, 1)
		}
	}
}

func TestSkipUnfinishedWordDecisionIsNotCachedWithSentence(t *testing.T) {
	t.Parallel()
	for _, chat := range []bool{false, true} {
		svc, _ := newSpellingNoiseService("tomorr")
		svc.SetFastPathChatFilters(chat)
		svc.SetSentenceCache(8)
		svc.SetFastPathSkipUnfinishedWord(true)
		for _, tc := range []struct {
			text string
			want int
		}{
			{"All is well.\nSee you tomorr", 0},
			{"All is well.\nSee you tomorr\nThanks.", 1},
			{"All is well.\nSee you tomorr", 0},
			{"All is well.\nSee you tomorr\n", 1},
		} {
			require.GreaterOrEqual(t, len(SegmentSentences(tc.text)), 2)
			requireStagedSuggestions(t, svc, Request{Text: tc.text}, tc.want)
		}
		hits, _ := svc.sentenceCache.stats()
		require.GreaterOrEqual(t, hits, uint64(4), "the last sentence must come from the cache")
	}
}

// reloadingCorrector gives a different dictionary answer for each call, as a reload can do.
type reloadingCorrector struct {
	spellingNoiseCorrector
	calls *atomic.Int64
}

func (c reloadingCorrector) HasLongerWord(string) bool { return c.calls.Add(1)%2 == 0 }

func TestSpellingNoiseUsesOneDecisionForScoreAndEdits(t *testing.T) {
	t.Parallel()
	const text = "see you tomorr"
	for _, tc := range []struct {
		firstCall int64
		rule      string
		model     Model
	}{
		{0, "SpellCheck", ModelHarper},
		{1, "SpellCheck", ModelHarper},
		{0, "GECTOR_REPLACE", ModelGECToR},
		{1, "GECTOR_REPLACE", ModelGECToR},
	} {
		calls := &atomic.Int64{}
		calls.Store(tc.firstCall)
		corrector := reloadingCorrector{spellingNoiseCorrector{word: "tomorr", rule: tc.rule, model: tc.model}, calls}
		st := &fakeStore{}
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, st, "m", fastPolicy())
		svc.SetFastPathSkipUnfinishedWord(true)
		var results []Correction
		final, err := svc.CorrectStaged(t.Context(), Request{Text: text}, func(preview Correction) {
			results = append(results, preview)
		})
		require.NoError(t, err)
		for _, result := range append(results, final) {
			require.Equal(t, score(text, result.Suggestions), result.Score, "%+v", tc)
		}
		require.EqualValues(t, len(final.Suggestions), st.count)
		if len(final.Suggestions) > 0 {
			require.Equal(t, applyAll(text, final.Suggestions), st.lastEvent.Suggestion)
		}
	}
}

// unfinishedWordFinder supplies the dictionary answer and gives no suggestions.
type unfinishedWordFinder struct{ word string }

func (unfinishedWordFinder) Name() Model { return "finder" }

func (unfinishedWordFinder) Correct(context.Context, Request) ([]Suggestion, error) { return nil, nil }

func (f unfinishedWordFinder) HasLongerWord(prefix string) bool { return prefix == f.word }

func TestSkipUnfinishedWordKeepsPunctuationWithoutPairedCapital(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text  string
		enabled     bool
		replacement string
	}{
		{"off", "We went home, they", false, ". They"},
		{"unfinished", "We went home, they", true, "."},
		{"space after", "We went home, they ", true, ". They"},
		{"more text after", "We went home, they left", true, ". They"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(fakePB{}, []Corrector{
				pairedCapitalizationTestCorrector{model: ModelHarper, target: ",", replacement: ".", category: CategoryPunctuation, confidence: .8},
				pairedCapitalizationTestCorrector{model: ModelGECToR, target: "they", replacement: "They", confidence: .9},
				unfinishedWordFinder{word: "they"},
			}, nil, &fakeStore{}, "m", fastPolicy())
			svc.SetCapitalizationFix(true)
			svc.SetFastPathPairedCapitalization(true, .85)
			svc.SetFastPathSkipUnfinishedWord(tc.enabled)
			result, err := svc.Correct(t.Context(), Request{Text: tc.text})
			require.NoError(t, err)
			require.Len(t, result.Suggestions, 1)
			require.Equal(t, tc.replacement, result.Suggestions[0].Replacement)
		})
	}
}

// overlapCase has a GECToR edit on the unfinished last word that wins the merge against a Harper edit.
type overlapCase struct {
	name, sentence string
	harper, gector spellingNoiseCorrector
}

func overlapCases() []overlapCase {
	return []overlapCase{
		{
			"last word", "I should of",
			spellingNoiseCorrector{word: "should of", rule: "ShouldHave", model: ModelHarper},
			spellingNoiseCorrector{word: "of", rule: "GECTOR_REPLACE", model: ModelGECToR, confidence: .99},
		},
		{
			"two words", "we met the the tomorr",
			spellingNoiseCorrector{word: "the the", rule: "RepeatedWords", model: ModelHarper},
			spellingNoiseCorrector{word: "the tomorr", rule: "GECTOR_REPLACE", model: ModelGECToR, confidence: .99},
		},
		{
			"advisory", "we met qwzx tomorr",
			spellingNoiseCorrector{word: "qwzx", rule: "SpellCheck", model: ModelHarper, noCandidate: true},
			spellingNoiseCorrector{word: "qwzx tomorr", rule: "GECTOR_REPLACE", model: ModelGECToR, confidence: .99},
		},
	}
}

func requireOneEditFrom(t *testing.T, result Correction, corrector spellingNoiseCorrector, message string) {
	t.Helper()
	require.Len(t, result.Suggestions, 1, message)
	require.Equal(t, corrector.rule, result.Suggestions[0].RuleID, message)
	span := result.Suggestions[0].Span
	require.Equal(t, corrector.word, result.Original[span.Start:span.End], message)
}

func TestHiddenGECToREditDoesNotWinTheMerge(t *testing.T) {
	t.Parallel()
	for _, tc := range overlapCases() {
		for _, filters := range []string{"none", "chat", "terse"} {
			t.Run(tc.name+"/"+filters, func(t *testing.T) {
				t.Parallel()
				svc := NewService(fakePB{}, []Corrector{tc.harper, tc.gector}, nil, &fakeStore{}, "m", fastPolicy())
				svc.SetSentenceCache(8)
				svc.SetFastPathChatFilters(filters == "chat")
				svc.SetFastPathTerseChatFilter(filters == "terse")
				svc.SetFastPathSkipUnfinishedWord(true)
				for _, step := range []struct {
					text string
					want spellingNoiseCorrector
				}{
					{tc.sentence, tc.harper},
					{"All is well.\n" + tc.sentence, tc.harper},
					{"All is well.\n" + tc.sentence, tc.harper},
					// The cached sentence is not the end of this text.
					{"All is well.\n" + tc.sentence + "\nThanks", tc.gector},
					{"All is well.\n" + tc.sentence, tc.harper},
				} {
					var previews []Correction
					final, err := svc.CorrectStaged(t.Context(), Request{Text: step.text, Advisory: true}, func(preview Correction) {
						previews = append(previews, preview)
					})
					require.NoError(t, err)
					requireOneEditFrom(t, previews[len(previews)-1], step.want, "preview of "+step.text)
					requireOneEditFrom(t, final, step.want, "final response for "+step.text)
				}
				hits, _ := svc.sentenceCache.stats()
				require.GreaterOrEqual(t, hits, uint64(4))
			})
		}
	}
}

// stylePassBuilder marks the style prompt, so that a test LLM can fail only the grammar call.
type stylePassBuilder struct{ fakePB }

func (stylePassBuilder) BuildStyle(req Request) Prompt {
	return Prompt{System: "style", User: req.Text}
}

func TestHiddenGECToREditDoesNotWinWhenTheFastPathStays(t *testing.T) {
	t.Parallel()
	const text = "I should of"
	tc := overlapCases()[0]
	grammarFails := llmFunc(func(_ context.Context, prompt Prompt) (string, error) {
		if prompt.System == "style" {
			return "I must of", nil
		}
		return "", context.DeadlineExceeded
	})
	escalate := EscalationPolicy{MinConfidence: .7, MaxSentenceLen: 1000, EscalateOnFastEdit: true}
	for _, mode := range []struct {
		name     string
		llm      LLMClient
		policy   EscalationPolicy
		picky    bool
		nbest    int
		verifier SemanticVerifier
	}{
		{name: "LLM error", llm: grammarFails, policy: escalate},
		{name: "short LLM output", llm: fakeLLM{out: ""}, policy: escalate},
		{name: "rejected LLM output", llm: fakeLLM{out: "Bananas"}, policy: escalate, verifier: fakeVerifier{sim: .1}},
		{
			name: "rejected N-best output", llm: &fakeNBestLLM{nbestOut: []string{"Bananas", "Bananas"}},
			policy: escalate, nbest: 2, verifier: fakeVerifier{sim: .1},
		},
		{name: "LLM error and style pass", llm: grammarFails, policy: escalate, picky: true},
		{name: "style pass only", llm: grammarFails, policy: fastPolicy(), picky: true},
	} {
		for _, chat := range []bool{false, true} {
			t.Run(mode.name, func(t *testing.T) {
				t.Parallel()
				svc := NewService(stylePassBuilder{}, []Corrector{tc.harper, tc.gector}, mode.llm, &fakeStore{}, "m", mode.policy)
				svc.SetSentenceCache(8)
				svc.SetFastPathChatFilters(chat)
				svc.SetNBest(mode.nbest, .5)
				svc.SetSemanticVerifier(mode.verifier, .8)
				svc.SetFastPathSkipUnfinishedWord(true)
				for _, prefix := range []string{"", "Fine.\n", "Fine.\n"} {
					result, err := svc.Correct(t.Context(), Request{Text: prefix + text, Picky: mode.picky})
					require.NoError(t, err)
					var kept []Suggestion
					for _, suggestion := range result.Suggestions {
						if suggestion.Span.Start >= len(prefix) {
							kept = append(kept, suggestion)
						}
					}
					result.Suggestions = kept
					requireOneEditFrom(t, result, tc.harper, prefix+text)
				}
			})
		}
	}
}

func TestFastPathSkipNameSpelling(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, word, rule string
		fixes                  []string
		drop                   bool
	}{
		{"inside a sentence", "We drove to Knysna today.", "Knysna", "SpellCheck", []string{"Known", "Kenya", "Kansas"}, true},
		{"start of a sentence", "Llandudno has a bus.", "Llandudno", "SpellCheck", []string{"Landed", "Laundry"}, true},
		{"possessive", "This is Llandudno's bus.", "Llandudno's", "SpellCheck", []string{"Laundry's"}, true},
		{"typographic possessive", "This is Llandudno’s bus.", "Llandudno’s", "SpellCheck", []string{"Laundry's"}, true},
		{"no list of fixes", "We drove to Knysna today.", "Knysna", "SpellCheck", nil, true},

		{"one edit", "We drove to Lodnon today.", "Lodnon", "SpellCheck", []string{"London", "Loudon"}, false},
		{"one edit in a short word", "Thi bus is late.", "Thi", "SpellCheck", []string{"The", "This"}, false},
		{"one near fix in the list", "We met Ewan today.", "Ewan", "SpellCheck", []string{"Edwin", "Evan"}, false},
		{"two edits in a long word", "Accomodatoin is free.", "Accomodatoin", "SpellCheck", []string{"Accommodation"}, false},
		{"two edits in eight letters", "Nolonger is one word here.", "Nolonger", "SpellCheck", []string{"Longer"}, false},
		{"lower case", "We drove to knysna today.", "knysna", "SpellCheck", []string{"known"}, false},
		{"all capitals", "We drove to KNYSNA today.", "KNYSNA", "SpellCheck", []string{"KNOWN"}, false},
		{"fix that is not one word", "We use Knysna today.", "Knysna", "SpellCheck", []string{"Known as"}, false},
		{"fix with an accent", "We use Knysna today.", "Knysna", "SpellCheck", []string{"Kéks"}, false},
		{"different rule", "We drove to Knysna today.", "Knysna", "OrthographicConsistency", []string{"Known"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, enabled := range []bool{false, true} {
				corrector := spellingNoiseCorrector{word: tc.word, rule: tc.rule, model: ModelHarper, fixes: tc.fixes}
				svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
				svc.SetFastPathSkipNameSpelling(enabled)
				want := 1
				if enabled && tc.drop {
					want = 0
				}
				requireStagedSuggestions(t, svc, Request{Text: tc.text}, want)
			}
		})
	}
}

func TestFastPathSkipNameSpellingHidesAdvisoryWithoutFix(t *testing.T) {
	t.Parallel()
	for word, visible := range map[string]int{"Qwzxkvbn": 0, "qwzxkvbn": 1} {
		corrector := spellingNoiseCorrector{word: word, rule: "SpellCheck", model: ModelHarper, noCandidate: true}
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
		svc.SetFastPathSkipNameSpelling(true)
		requireStagedSuggestions(t, svc, Request{Text: "We use " + word + " daily.", Advisory: true}, visible)
	}
}

func TestFastPathChatSkipDistantSpelling(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, word string
		fixes      []string
		drop       bool
	}{
		{"name", "sonoff", []string{"snuff", "runoff"}, true},
		{"possessive", "sonoff's", []string{"snuff's"}, true},
		{"capital letter", "Sonoff", []string{"Snuff"}, true},
		{"all capitals", "SONOFF", []string{"SNUFF"}, true},
		{"abbreviation", "usb", []string{"use", "us"}, true},
		{"one letter changed in a short word", "psu", []string{"psi"}, true},
		{"one letter too many in a short word", "agy", []string{"ag"}, true},
		{"no list of fixes", "traefik", nil, true},

		{"one letter too many", "windoow", []string{"window"}, false},
		{"one letter changed", "windov", []string{"window"}, false},
		{"exchange", "caht", []string{"cut", "chat"}, false},
		{"exchange in a short word", "cta", []string{"cat"}, false},
		{"missing letter in a short word", "wht", []string{"what"}, false},
		{"two edits in a long word", "colission", []string{"collision"}, false},
		{"near fix is last", "colission", []string{"condition", "coalition", "collision"}, false},
		{"only the capital letter", "youtube", []string{"YouTube"}, false},
		{"missing apostrophe", "dont", []string{"don't"}, false},
		{"missing space", "alot", []string{"a lot"}, false},
		{"accent", "sonöff", []string{"snuff"}, false},
		{"accent in the fix", "cafe", []string{"café"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixes := tc.fixes
			corrector := spellingNoiseCorrector{word: tc.word, rule: "SpellCheck", model: ModelHarper, fixes: fixes}
			for _, enabled := range []bool{false, true} {
				for _, source := range []Source{SourceOpenCode, SourceVencord, SourceBrowser, ""} {
					svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
					svc.SetFastPathChatSkipDistantSpelling(enabled)
					want := 1
					if enabled && tc.drop && (source == SourceOpenCode || source == SourceVencord) {
						want = 0
					}
					requireStagedSuggestions(t, svc, Request{Text: "We use " + tc.word + " here.", Source: source}, want)
				}
			}
		})
	}
}

func TestDistantSpellingKeepsOtherRules(t *testing.T) {
	t.Parallel()
	corrector := spellingNoiseCorrector{word: "sonoff", rule: "OrthographicConsistency", model: ModelHarper, fixes: []string{"snuff"}}
	svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
	svc.SetFastPathChatSkipDistantSpelling(true)
	requireStagedSuggestions(t, svc, Request{Text: "We use sonoff here.", Source: SourceOpenCode}, 1)
}

func TestUserDictionaryWordIsKnownWithPossessive(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]int{"Knysna's": 0, "knysna’s": 0, "Kaysna's": 1} {
		corrector := spellingNoiseCorrector{word: word, rule: "SpellCheck", model: ModelHarper, fixes: []string{"Known's"}}
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
		svc.SetWordAllowlist(fakeWords{"knysna": true})
		requireStagedSuggestions(t, svc, Request{Text: "This is " + word + " bus."}, want)
	}
}

type fakeWords map[string]bool

func (words fakeWords) Contains(word string) bool { return words[strings.ToLower(word)] }
