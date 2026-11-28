package correction

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFastPathChatFilterRules(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, span, replacement string
		model                         Model
		category                      string
		drop                          bool
	}{
		{"chat term", "lol, not yet", "lol", "loll", ModelHarper, CategorySpelling, true},
		{"chat term uppercase", "TBH the timing is good", "TBH", "THE", ModelHarper, CategorySpelling, true},
		{"chat term substring", "a lollipop", "loll", "lol", ModelHarper, CategorySpelling, false},
		{"chat term as grammar", "lol, not yet", "lol", "loll", ModelHarper, CategoryGrammar, false},
		{"chat term GECToR", "tbh it works", "tbh", "the", ModelGECToR, CategorySpelling, false},
		{"other all caps", "the AAA header", "AAA", "AA", ModelHarper, CategorySpelling, false},
		{"digit", "the UTF-16 value", "UTF", "Uhf", ModelHarper, CategorySpelling, true},
		{"underscore", "use GF_LOG_LEVEL here", "GF", "Go", ModelHarper, CategorySpelling, true},
		{"plus", "compile C++", "C", "See", ModelHarper, CategorySpelling, true},
		{"flag", "try --fresh-now", "fresh", "flesh", ModelHarper, CategorySpelling, true},
		{"internal dot", "see arr.length", "length", "Length", ModelHarper, CategorySpelling, true},
		{"terminal dot", "read the wurd.", "wurd", "word", ModelHarper, CategorySpelling, false},
		{"backticks", "read `wurd` now", "wurd", "word", ModelHarper, CategorySpelling, true},
		{"double backticks", "read ``a ` bbd`` now", "bbd", "bad", ModelHarper, CategorySpelling, true},
		{"unmatched backtick", "read `wurd now", "wurd", "word", ModelHarper, CategorySpelling, false},
		{"outside backticks", "read `here` and wurd", "wurd", "word", ModelHarper, CategorySpelling, false},
		{"code marker outside span token", "read §wurđ! then C++", "wurđ", "word", ModelHarper, CategorySpelling, false},
		{"message start", "we can go now", "we", "We", ModelGECToR, CategoryGrammar, true},
		{"line start", "one thing\n \télan ahead", "élan", "Élan", ModelGECToR, CategoryGrammar, true},
		{"mixed case message", "we can meet Mia", "we", "We", ModelGECToR, CategoryGrammar, false},
		{"terminal punctuation", "we can go now!", "we", "We", ModelGECToR, CategoryGrammar, false},
		{"not a line start", "first. we can go", "we", "We", ModelGECToR, CategoryGrammar, false},
		{"Harper capitalization", "we can go now", "we", "We", ModelHarper, CategoryGrammar, false},
		{"not capitalization only", "we can go now", "we", "Well", ModelGECToR, CategoryGrammar, false},
		{"contraction loses stem", "I can't believe it worked.", "can't", "n't", ModelGECToR, CategoryGrammar, true},
		{"curly contraction loses stem", "I’m fine", "I’m", "’m", ModelGECToR, CategoryGrammar, true},
		{"contraction retains stem", "She don't know", "don't", "doesn't", ModelGECToR, CategoryGrammar, false},
		{"Harper contraction", "I'm fine", "I'm", "'m", ModelHarper, CategoryGrammar, false},
		{"opening nah comma", "Nah I can wait", "Nah", "Nah,", ModelGECToR, CategoryGrammar, true},
		{"non-opening nah comma", "well nah I can wait", "nah", "nah,", ModelGECToR, CategoryGrammar, false},
		{"different nah punctuation", "nah we'll wait", "nah", "nah!", ModelGECToR, CategoryGrammar, false},
		{"perfect auxiliary", "They have Gone home", "have", "had", ModelGECToR, CategoryGrammar, true},
		{"perfect auxiliary on new line", "He has\neaten", "has", "had", ModelGECToR, CategoryGrammar, true},
		{"unknown participle", "He has a dog", "has", "had", ModelGECToR, CategoryGrammar, false},
		{"non-perfect auxiliary", "He was gone", "was", "had", ModelGECToR, CategoryGrammar, false},
		{"explicit code line", "i++; return arr.length;", "return", "Return", ModelHarper, CategoryGrammar, true},
		{"code needs several markers", "Use C++ and obj.field", "Use", "Uses", ModelGECToR, CategoryGrammar, false},
		{"flag span", "pass --long-mode here", "long-mode", "long mode", ModelGECToR, CategoryGrammar, true},
		{"flag dash", "pass --long-mode here", "--", "–", ModelHarper, CategoryTypography, true},
		{"hyphen before flag", "pass --long-mode here", "pass", "pass-", ModelGECToR, CategoryGrammar, true},
		{"hyphen before prose", "a well known fact", "well", "well-", ModelGECToR, CategoryGrammar, false},
		{"LLM does not use the chat filters", "pass --long-mode here", "--", "–", ModelLLM, CategoryTypography, false},
		{"targeted build guard absent", "that build finally passed", "build", "building", ModelGECToR, CategoryGrammar, false},
		{"targeted docker guard absent", "run docker compose", "docker", "Docker", ModelHarper, CategorySpelling, false},
		{"targeted neither guard absent", "Neither of the answers was correct", "was", "were", ModelGECToR, CategoryGrammar, false},
		{"targeted contraction guard absent", "It's been a while", "It's", "Its", ModelHarper, CategoryGrammar, false},
		{"targeted opening Who's guard absent", "Who's there?", "Who's", "who's", ModelHarper, CategoryGrammar, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := strings.Index(tc.text, tc.span)
			require.GreaterOrEqual(t, start, 0)
			suggestion := Suggestion{
				Span: Span{start, start + len(tc.span)}, Replacement: tc.replacement,
				Model: tc.model, Category: tc.category, Confidence: 0.35,
			}
			got := filterFastPathChatSuggestions(tc.text, []Suggestion{suggestion}, func(word string) bool {
				return word == "gone" || word == "eaten"
			})
			if tc.drop {
				require.Empty(t, got)
			} else {
				require.Equal(t, []Suggestion{suggestion}, got)
			}
		})
	}
}

func TestFastPathChatFilterPreservesUnrelatedSuggestions(t *testing.T) {
	t.Parallel()
	text := "lol the wurd"
	winner := Suggestion{Span: Span{0, 3}, Replacement: "loll", Model: ModelHarper, Category: CategorySpelling}
	keep := Suggestion{Span: Span{8, 12}, Replacement: "word", Model: ModelHarper, Category: CategorySpelling}
	input := []Suggestion{winner, keep}
	require.Equal(t, []Suggestion{keep}, filterFastPathChatSuggestions(text, input, nil))
	require.Equal(t, []Suggestion{winner, keep}, input)
}

func TestFastPathChatFilterLeavesInvalidSpanAlone(t *testing.T) {
	t.Parallel()
	invalid := Suggestion{Span: Span{1, 4}, Model: ModelHarper, Category: CategorySpelling}
	require.Equal(t, []Suggestion{invalid}, filterFastPathChatSuggestions("élo", []Suggestion{invalid}, nil))
}

func TestServiceFastPathChatFiltersFlagAndPostMerge(t *testing.T) {
	t.Parallel()
	request := Request{Text: "lol the wurd"}
	winner := Suggestion{Span: Span{0, 3}, Replacement: "loll", Model: ModelHarper, Category: CategorySpelling, Confidence: .95}
	overlap := Suggestion{Span: Span{0, 3}, Replacement: "well", Model: ModelGECToR, Confidence: .80}
	other := Suggestion{Span: Span{8, 12}, Replacement: "word", Model: ModelGECToR, Confidence: .90}
	var defaultReply []byte
	for _, mode := range []string{"default", "off", "on"} {
		t.Run(mode, func(t *testing.T) {
			store := &fakeStore{}
			svc := NewService(fakePB{}, []Corrector{
				fakeCorrector{name: string(ModelHarper), sugs: []Suggestion{winner}},
				fakeCorrector{name: string(ModelGECToR), sugs: []Suggestion{overlap, other}},
			}, nil, store, "m", fastPolicy())
			if mode != "default" {
				svc.SetFastPathChatFilters(mode == "on")
			}
			var previews []Correction
			got, err := svc.CorrectStaged(context.Background(), request, func(preview Correction) {
				previews = append(previews, preview)
			})
			require.NoError(t, err)
			require.Len(t, previews, 2)
			encoded, err := json.Marshal(got)
			require.NoError(t, err)
			if mode == "on" {
				require.Empty(t, previews[0].Suggestions)
				require.Equal(t, []Suggestion{other}, previews[1].Suggestions)
				require.Len(t, got.Suggestions, 1)
				require.Equal(t, "word", got.Suggestions[0].Replacement)
				require.Equal(t, "lol the word", store.lastEvent.Suggestion)
				return
			}
			require.Equal(t, []Suggestion{winner, other}, previews[1].Suggestions)
			require.Equal(t, "loll the word", store.lastEvent.Suggestion)
			if mode == "default" {
				defaultReply = encoded
			} else {
				require.Equal(t, defaultReply, encoded)
			}
		})
	}
}

type chatCapitalizationCorrector struct{}

func (chatCapitalizationCorrector) Name() Model { return ModelGECToR }

func (chatCapitalizationCorrector) Correct(_ context.Context, req Request) ([]Suggestion, error) {
	if start := strings.Index(req.Text, "we "); start >= 0 {
		return []Suggestion{{Span: Span{start, start + 2}, Replacement: "We", Model: ModelGECToR}}, nil
	}
	return nil, nil
}

func TestServiceFastPathChatFiltersUseWholeRequest(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text string
		want int
	}{
		{"Before.\nwe can go now", 1},
		{"before.\nwe can go now", 0},
	} {
		t.Run(tc.text, func(t *testing.T) {
			require.Len(t, SegmentSentences(tc.text), 2)
			svc := NewService(fakePB{}, []Corrector{chatCapitalizationCorrector{}}, nil, &fakeStore{}, "m", fastPolicy())
			svc.SetFastPathChatFilters(true)
			got, err := svc.CorrectStaged(context.Background(), Request{Text: tc.text}, func(preview Correction) {
				require.Len(t, preview.Suggestions, tc.want)
			})
			require.NoError(t, err)
			require.Len(t, got.Suggestions, tc.want)
		})
	}
}
