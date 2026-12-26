package correction

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFastPathChatFilterRules(t *testing.T) {
	t.Parallel()
	emphasisTypo := "definately" //nolint:misspell // intentional fixture
	tomorrowTypo := "Tommorow"   //nolint:misspell // intentional fixture
	receiveTypo := "recieve"     //nolint:misspell // intentional fixture
	for _, tc := range []struct {
		name, text, span, replacement string
		model                         Model
		category                      string
		drop                          bool
	}{
		{"chat term", "lol, not yet", "lol", "loll", ModelHarper, CategorySpelling, true},
		{"chat term uppercase", "TBH the timing is good", "TBH", "THE", ModelHarper, CategorySpelling, true},
		{"chat term substring", "a lollipop", "loll", "lol", ModelHarper, CategorySpelling, false},
		{"chat term as grammar", "lol, not yet", "lol", "loll", ModelHarper, CategoryGrammar, true},
		{"chat expansion brb", "brb, someone's at the door", "brb", "be right back", ModelHarper, CategoryStyle, true},
		{"chat expansion tbh", "same tbh", "tbh", "to be honest", ModelHarper, CategoryGrammar, true},
		{"chat expansion omg", "omg the cat did it", "omg", "oh my god", ModelHarper, CategoryGrammar, true},
		{"chat term GECToR", "tbh it works", "tbh", "the", ModelGECToR, CategorySpelling, false},
		{"all caps acronym", "the AAA header", "AAA", "AA", ModelHarper, CategorySpelling, true},
		{"numbered acronym", "Offsets are UTF-16 code units, not bytes.", "UTF", "Uhf", ModelHarper, CategorySpelling, true},
		{"uppercase snake case", "Set GF_LLM_BASE_URL first.", "GF", "Go", ModelHarper, CategorySpelling, true},
		{"digit in prose", "This is the 3rd-quater report.", "quater", "quarter", ModelHarper, CategorySpelling, false},
		{"markdown emphasis", "That was _" + emphasisTypo + "_ me.", emphasisTypo, "definitely", ModelHarper, CategorySpelling, false},
		{"markdown delimiter removal", "That was _" + emphasisTypo + "_ me.", "_" + emphasisTypo, "definitely", ModelGECToR, CategoryGrammar, true},
		{"markdown delimiter preserved", "That was _" + emphasisTypo + "_ me.", "_" + emphasisTypo, "_definitely", ModelGECToR, CategoryGrammar, false},
		{"Discord bold opening removed", "Read **two words** now.", "**two", "two", ModelGECToR, CategoryGrammar, true},
		{"Discord bold closing width changed", "Read (**two words**), please.", "words**),", "words*),", ModelGECToR, CategoryGrammar, true},
		{"Discord italic marker changed", "Read (*two words*), please.", "*two", "_two", ModelGECToR, CategoryGrammar, true},
		{"Discord triple marker removed", "Read ***two words***.", "***", "", ModelGECToR, CategoryGrammar, true},
		{"Discord strike marker removed", "Read ~~two words~~.", "words~~", "words", ModelGECToR, CategoryGrammar, true},
		{"Discord spoiler marker removed", "Read ||two words||.", "||two", "two", ModelGECToR, CategoryGrammar, true},
		{"Discord underscore across words", "Read _two words_.", "_two", "two", ModelGECToR, CategoryGrammar, true},
		{"Discord underline across words", "Read __two words__.", "words__", "words", ModelGECToR, CategoryGrammar, true},
		{"Discord bold kept in correction", "Read (**two word**), please.", "word**", "words**", ModelGECToR, CategoryGrammar, false},
		{"Discord fix inside bold", "Read **two word** now.", "word", "words", ModelGECToR, CategoryGrammar, false},
		{"Discord unmatched marker", "Read **two words now.", "**two", "two", ModelGECToR, CategoryGrammar, false},
		{"Discord escaped opening marker", `Read \**two words** now.`, "**two", "two", ModelGECToR, CategoryGrammar, false},
		{"format placeholder deletion", "Read\ufeff this.", "\ufeff", "", ModelGECToR, CategoryGrammar, true},
		{"format insertion", "Read this.", "Read", "Read\u2060", ModelHarper, CategoryGrammar, true},
		{"format substitution", "Read\u200d this.", "\u200d", "\u200c", ModelGECToR, CategoryGrammar, true},
		{"word deletion next to format character", "Read this\u200b now.", "this\u200b", "\u200b", ModelGECToR, CategoryGrammar, false},
		{"normal space deletion", "Read this.", " ", "", ModelGECToR, CategoryGrammar, false},
		{"LLM can edit a format character", "Read\ufeff this.", "\ufeff", "", ModelLLM, CategoryGrammar, false},
		{"missing space after period", "We left." + tomorrowTypo + " we return.", tomorrowTypo, "Tomorrow", ModelHarper, CategorySpelling, false},
		{"hyphen in prose", "Sorry, I did not -" + receiveTypo + " the message.", receiveTypo, "receive", ModelHarper, CategorySpelling, false},
		{"snake case", "use foo_bar here", "bar", "Bar", ModelHarper, CategorySpelling, true},
		{"camel case", "use fooBar here", "Bar", "Bore", ModelHarper, CategorySpelling, true},
		{"internal dot", "see arr.length", "length", "Length", ModelHarper, CategorySpelling, true},
		{"terminal dot", "read the wurd.", "wurd", "word", ModelHarper, CategorySpelling, false},
		{"backticks", "read `wurd` now", "wurd", "word", ModelHarper, CategorySpelling, true},
		{"double backticks", "read ``a ` bbd`` now", "bbd", "bad", ModelHarper, CategorySpelling, true},
		{"unmatched backtick", "read `wurd now", "wurd", "word", ModelHarper, CategorySpelling, false},
		{"opening backtick removed", "don't use `latest` as a tag", "`latest", "latest", ModelGECToR, CategoryGrammar, true},
		{"closing backtick removed", "don't use `latest` as a tag", "latest`", "latest", ModelGECToR, CategoryGrammar, true},
		{"backtick added", "use `a b` now", "b`", "b``", ModelGECToR, CategoryGrammar, true},
		{"code changed after the opening backtick", "don't use `latest` as a tag", "`latest", "`Latest", ModelGECToR, CategoryGrammar, true},
		{"code changed between two backticks", "run `greb` again", "`greb`", "`grep`", ModelGECToR, CategoryGrammar, true},
		{"backticks moved to a different word", "Run `ls`, then ls.", "`ls`, then ls", "ls, then `ls`", ModelGECToR, CategoryGrammar, true},
		{"text added after the opening backtick", "Use `ls` now.", "`", "`,", ModelGECToR, CategoryGrammar, true},
		{"word next to a code span", "he use `grep` daily", "use", "uses", ModelGECToR, CategoryGrammar, false},
		{"code fence removed", "run this\n```\nls\n```\nagain", "```\nls", "ls", ModelGECToR, CategoryGrammar, true},
		{"comma after a code span", "stop `nginx` then start it", "`nginx`", "`nginx`,", ModelGECToR, CategoryGrammar, true},
		{"comma after a closing backtick", "stop `sudo nginx` then start it", "nginx`", "nginx`,", ModelGECToR, CategoryGrammar, true},
		{"word before a code span", "he use `grep` daily", "use `grep`", "uses `grep`", ModelGECToR, CategoryGrammar, true},
		{"outside backticks", "read `here` and wurd", "wurd", "word", ModelHarper, CategorySpelling, false},
		{"code marker outside span token", "read §wurđ! then C++", "wurđ", "word", ModelHarper, CategorySpelling, false},
		{"message start", "we can go now", "we", "We", ModelGECToR, CategoryGrammar, true},
		{"line start", "one thing\n \twe can go", "we", "We", ModelGECToR, CategoryGrammar, true},
		{"deliberate lowercase proper noun", "taipei looks great tonight", "taipei", "Taipei", ModelGECToR, CategoryGrammar, true},
		{"deliberate lowercase personal pronoun", "i can pick it up", "i", "I", ModelGECToR, CategoryGrammar, true},
		{"deliberate lowercase interior pronoun", "sure i can pick it up", "i", "I", ModelHarper, CategoryGrammar, true},
		{"deliberate lowercase acronym", "ok we can go", "ok", "OK", ModelGECToR, CategoryGrammar, true},
		{"CJK terminator", "👍\nélise can take this。", "élise", "Élise", ModelGECToR, CategoryGrammar, false},
		{"quoted terminator", "élise said “no.”", "élise", "Élise", ModelGECToR, CategoryGrammar, false},
		{"CJK terminator function word", "👍\nwe can take this。", "we", "We", ModelGECToR, CategoryGrammar, false},
		{"Unicode sentence terminal property", "we can go।", "we", "We", ModelGECToR, CategoryGrammar, false},
		{"quoted terminator function word", "we said “no.”", "we", "We", ModelGECToR, CategoryGrammar, false},
		{"mixed case message", "we can meet Mia", "we", "We", ModelGECToR, CategoryGrammar, true},
		{"mixed case message from Harper", "the API returns an error", "the", "The", ModelHarper, CategoryGrammar, true},
		{"mixed case question", "is the API up?", "is", "Is", ModelGECToR, CategoryGrammar, true},
		{"mixed case list item", "- the API is up", "the", "The", ModelHarper, CategoryGrammar, true},
		{"mixed case full sentence", "the API is up.", "the", "The", ModelHarper, CategoryGrammar, false},
		{"name in mixed case message", "ask mia about the API", "mia", "Mia", ModelGECToR, CategoryGrammar, false},
		{"other sentence has a capital", "the API is up. We can start", "the", "The", ModelHarper, CategoryGrammar, false},
		{"other line has a capital", "the API is up\nWe can start", "the", "The", ModelHarper, CategoryGrammar, false},
		{"first sentence has a capital", "The API is up. we can start", "we", "We", ModelHarper, CategoryGrammar, false},
		{"all sentences in lower case", "the API is up. we can start", "we", "We", ModelHarper, CategoryGrammar, true},
		{"terminal punctuation", "we can go now!", "we", "We", ModelGECToR, CategoryGrammar, false},
		{"inside lowercase message", "first. we can go", "we", "We", ModelGECToR, CategoryGrammar, true},
		{"deliberate lowercase Harper capitalization", "we can go now", "we", "We", ModelHarper, CategoryGrammar, true},
		{"not capitalization only", "we can go now", "we", "Well", ModelGECToR, CategoryGrammar, false},
		{"contraction loses stem", "I can't believe it worked.", "can't", "n't", ModelGECToR, CategoryGrammar, true},
		{"curly contraction loses stem", "I’m fine", "I’m", "’m", ModelGECToR, CategoryGrammar, true},
		{"contraction retains stem", "She don't know", "don't", "doesn't", ModelGECToR, CategoryGrammar, false},
		{"Harper contraction", "I'm fine", "I'm", "'m", ModelHarper, CategoryGrammar, false},
		{"opening nah comma with I contraction", "nah I'm good, thanks though", "nah", "nah,", ModelGECToR, CategoryGrammar, true},
		{"opening yeah comma", "yeah I'll wait", "yeah", "yeah,", ModelGECToR, CategoryGrammar, true},
		{"opening yep comma", "yep i can wait", "yep", "yep,", ModelGECToR, CategoryGrammar, true},
		{"opening nope comma", "nope it works", "nope", "nope,", ModelGECToR, CategoryGrammar, true},
		{"opening capitalized nah comma", "Nah I can wait", "Nah", "Nah,", ModelGECToR, CategoryGrammar, false},
		{"opening nah in a complete sentence", "nah i can wait.", "nah", "nah,", ModelGECToR, CategoryGrammar, false},
		{"opening vocative", "Nah man, I never said that.", "Nah", "Nah,", ModelGECToR, CategoryGrammar, false},
		{"lowercase opening vocative", "nah man, i never said that", "nah", "nah,", ModelGECToR, CategoryGrammar, false},
		{"non-opening nah comma", "well nah I can wait", "nah", "nah,", ModelGECToR, CategoryGrammar, false},
		{"different nah punctuation", "nah we'll wait", "nah", "nah!", ModelGECToR, CategoryGrammar, false},
		{"past time yesterday", "By noon yesterday she has eaten lunch.", "has", "had", ModelGECToR, CategoryGrammar, false},
		{"past time clause", "By the time I got home, she has eaten lunch.", "has", "had", ModelGECToR, CategoryGrammar, false},
		{"unknown participle", "He has a dog", "has", "had", ModelGECToR, CategoryGrammar, false},
		{"non-perfect auxiliary", "He was gone", "was", "had", ModelGECToR, CategoryGrammar, false},
		{"explicit code span", "`i++; return arr.length;`", "return", "Return", ModelHarper, CategoryGrammar, true},
		{"explicit raw code line", "i++; return arr.length > 0 ? arr[0] : null;", "length", "Length", ModelHarper, CategoryGrammar, true},
		{"prose beside code", "I wrote i++; via obj.field, but this are wrong.", "are", "is", ModelGECToR, CategoryGrammar, false},
		{"code needs several markers", "Use C++ and obj.field", "Use", "Uses", ModelGECToR, CategoryGrammar, false},
		{"flag span", "git --long-mode here", "long-mode", "long mode", ModelGECToR, CategoryGrammar, true},
		{"flag dash", "git --long-mode here", "--", "–", ModelHarper, CategoryTypography, true},
		{"hyphen before flag", "Pass --no-verify only when needed.", "Pass", "Pass-", ModelGECToR, CategoryGrammar, true},
		{"long flag anywhere", "Pass --no-verify only when needed.", "--", "–", ModelHarper, CategoryTypography, true},
		{"hyphen before prose", "a well known fact", "well", "well-", ModelGECToR, CategoryGrammar, false},
		{"LLM does not use the chat filters", "pass --long-mode here", "--", "–", ModelLLM, CategoryTypography, false},
		{"targeted build guard absent", "that build finally passed", "build", "building", ModelGECToR, CategoryGrammar, false},
		{"targeted docker guard absent", "Run docker compose.", "docker", "Docker", ModelHarper, CategorySpelling, false},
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
			got := newFastPathChatContext(tc.text).filter([]Suggestion{suggestion})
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
	require.Equal(t, []Suggestion{keep}, newFastPathChatContext(text).filter(input))
	require.Equal(t, []Suggestion{winner, keep}, input)
}

func TestFastPathChatFilterScansLongLineOnce(t *testing.T) {
	text := "a " + strings.Repeat("Api ", 50_000)
	capital := Suggestion{Span: Span{0, 1}, Replacement: "A", Model: ModelHarper, Category: CategoryGrammar}
	start := time.Now()
	require.Empty(t, newFastPathChatContext(text).filter([]Suggestion{capital}))
	require.Less(t, time.Since(start), 100*time.Millisecond)
}

func TestFastPathChatFilterScansSentenceStartsOnlyForCapitals(t *testing.T) {
	t.Parallel()
	chat := newFastPathChatContext("the API wrks well")
	chat.filter([]Suggestion{{Span: Span{8, 12}, Replacement: "works", Model: ModelHarper, Category: CategorySpelling}})
	require.False(t, chat.scannedStarts)
}

func TestFastPathChatFilterLeavesInvalidSpanAlone(t *testing.T) {
	t.Parallel()
	invalid := Suggestion{Span: Span{1, 4}, Model: ModelHarper, Category: CategorySpelling}
	require.Equal(t, []Suggestion{invalid}, newFastPathChatContext("élo").filter([]Suggestion{invalid}))
}

func TestServiceFastPathChatFiltersFlagAndPreMerge(t *testing.T) {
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
				require.Equal(t, []Suggestion{overlap, other}, previews[1].Suggestions)
				require.Len(t, got.Suggestions, 2)
				require.Equal(t, "well", got.Suggestions[0].Replacement)
				require.Equal(t, "well the word", store.lastEvent.Suggestion)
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
	svc := NewService(fakePB{}, []Corrector{chatCapitalizationCorrector{}}, nil, &fakeStore{}, "m", fastPolicy())
	svc.SetFastPathChatFilters(true)
	svc.SetSentenceCache(8)
	for _, tc := range []struct {
		text string
		want int
	}{
		{"Before.\nwe can go now", 1},
		{"before.\nwe can go now", 0},
	} {
		t.Run(tc.text, func(t *testing.T) {
			require.Len(t, SegmentSentences(tc.text), 2)
			got, err := svc.CorrectStaged(context.Background(), Request{Text: tc.text}, func(preview Correction) {
				require.Len(t, preview.Suggestions, tc.want)
			})
			require.NoError(t, err)
			require.Len(t, got.Suggestions, tc.want)
		})
	}
	hits, _ := svc.sentenceCache.stats()
	require.Positive(t, hits)
}
