package correction

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsAfrikaansSentence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text string
		want       bool
	}{
		{"usual sentence", "Ons gaan môre met die trein stad toe.", true},
		{"no capital, no accent", "ek weet nie hoekom hy so laat is nie", true},
		{"article with a straight apostrophe", "Server op 'n rak.", true},
		{"article with a typographic apostrophe", "Server op ’n rak.", true},
		{"English technical terms", "Die server gee weer 'n timeout op die staging cluster.", true},
		{"weak words only", "Die server room is te warm.", true},
		{"two words", "Baie dankie!", true},
		{"one word", "Hoekom?", true},
		{"loan words only", "Ja nee, lekker.", true},
		{"start of a sentence", "Ek is", true},

		{"empty", "", false},
		{"no words", "123 -> 456 :)", false},
		{"usual English", "The train is late again today.", false},
		{"loan words in English", "the braai is lekker, thanks boet", false},
		{"loan word at the start", "Ja, run it", false},
		{"loan word and unknown words", "Dankie bud, works great", false},
		{"words of the two languages", "was in my hand so warm", false},
		{"one weak word", "run te tests again", false},
		{"weak words and an English word", "Pick 'n Pay is op the corner", false},
		{"English that Afrikaans can also have", "Sorry, was in bed", false},
		{"names", "Meeting with Knysna se Groot Huis Boerdery", false},
		{"as many English words", "she said hoekom nobody knew", false},
		{"too many unknown words", "deploy staging cluster hoekom failed twice", false},
		{"identifiers", "rename nie_ek to ek.nie", false},
		{"typing error for will", "wil fix asap", false},
		{"typing error for better", "beter logging", false},
		{"typing error in a command", "beter --help", false},
		{"typing error for regulations", "regs updatd", false},
		{"English noun", "ewe lambs grazze", false},
		{"product name", "deploy winkel config", false},
		{"typing error for nice", "nie work", false},
		{"typing error for has", "jas anyone seen logs", false},
		{"typing error for good", "goed job mate", false},
		{"one Afrikaans word in a short fragment", "check hulle logs", false},
		{"Afrikaans words that are typing errors in English", "Goed, ons kan môre werk.", true},
		{"short sentence with one unknown word", "Jy skarrel!", true},
		{"German with a word of Afrikaans", "alles gut", false},
		{"German", "Der Hund ist groß und schläft.", false},

		{"button of a web page", "Voeg by mandjie", true},
		{"heading", "Gestoorde lisensies", true},
		{"one long word", "Gebruikersnaam", true},
		{"one unknown word for two Afrikaans words", "Gestoorde lisensies zzyx", true},
		{"word of the two languages", "Gestoorde produk hand", true},
		{"compound that is not in the list", "Vergunning-aansoek", true},
		{"compound with a name", "WhatsApp-nommer", true},
		{"compound with four parts", "gestoorde-lisensies-mandjie-produkte", true},
		{"compound with five parts", "gestoorde-lisensies-mandjie-produkte-lisensies", false},
		{"unknown name", "Gestoorde Zzyxland", true},
		{"three words near to English", "lae prys tred", true},
		{"one word near to English and a usual word", "Tom is dik.", true},
		{"name near to English", "My name is Zorin El - Vashka.", false},
		{"English grammar word", "the gestoorde lisensies", false},
		{"one unknown word for one Afrikaans word", "gestoorde zzyx", false},
		{"as many unknown words", "gestoorde lisensies hand water zzyx zzyy", false},
		{"only words of the two languages", "hand water", false},
		{"typing error for please", "plase", false},
		{"typing error for trend", "tred", false},
		{"typing error for week", "wek", false},
		{"typing error for telemetry", "telemetrie status", false},
		{"typing error for doesn't", "dosent", false},
		{"two typing errors", "plase tred", false},
		{"compound with a typing error", "zzyx-tred", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, isAfrikaansSentence(tc.text), tc.text)
		})
	}
}

func TestAfrikaansWordListHasEachWordOnce(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for line := range strings.Lines(afrikaansWordList) {
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		for _, word := range strings.Fields(line) {
			require.False(t, seen[word], "%q is in the list two times", word)
			require.Equal(t, strings.ToLower(word), word)
			seen[word] = true
		}
	}
	require.Len(t, afrikaansWordGroups(), len(seen))
	require.Greater(t, len(seen), 500)
}

func TestAfrikaansLexiconGivesEachWord(t *testing.T) {
	t.Parallel()
	results := map[string]lexiconResult{"": onlyAfrikaans, "~": nearEnglish, "=": alsoEnglish}
	previous, count := "", 0
	for line := range strings.Lines(afrikaansLexicon) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(line, "#") {
			continue
		}
		word := lexiconEntry(line)
		if word <= previous || searchAfrikaansLexicon(word) != results[line[len(word):]] {
			t.Fatalf("line %q after %q: the search gives %d", line, previous, searchAfrikaansLexicon(word))
		}
		previous = word
		count++
	}
	require.Greater(t, count, 100_000)
	for _, word := range []string{"", "#", "a#", "zzyx", "êzzyx", "\U0001f600"} {
		require.Equal(t, notInLexicon, searchAfrikaansLexicon(word), word)
	}
}

func TestAfrikaansLexiconIsNotUsedForVeryLongSentences(t *testing.T) {
	t.Parallel()
	require.True(t, isAfrikaansSentence(strings.Repeat("gestoorde ", 1000)))
	require.False(t, isAfrikaansSentence(strings.Repeat("gestoorde ", 1001)))
	require.False(t, isAfrikaansSentence(strings.Repeat("gestoorde-", 20_000)+"lisensies"), "one word with many parts")
}

// markEachWord gives one suggestion for each word and records the texts that it gets.
type markEachWord struct {
	mu    sync.Mutex
	texts []string
}

func (*markEachWord) Name() Model { return ModelHarper }

func (m *markEachWord) Correct(_ context.Context, req Request) ([]Suggestion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.texts = append(m.texts, req.Text)
	var suggestions []Suggestion
	position := 0
	for _, word := range strings.Fields(req.Text) {
		start := position + strings.Index(req.Text[position:], word)
		position = start + len(word)
		suggestions = append(suggestions, Suggestion{
			Span: Span{start, position}, Replacement: word + "x", Model: ModelHarper, Category: CategorySpelling, RuleID: "SpellCheck", Confidence: .95,
		})
	}
	return suggestions, nil
}

func markedWords(text string, suggestions []Suggestion) string {
	words := make([]string, len(suggestions))
	for i, suggestion := range suggestions {
		words[i] = text[suggestion.Span.Start:suggestion.Span.End]
	}
	return strings.Join(words, " ")
}

func TestAfrikaansSentencesGetNoSuggestions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, marked string
		checked            []string // the sentences that the engine gets for the final response
	}{
		{"Afrikaans message", "Ek is môre weer hier.", "", nil},
		{"two Afrikaans sentences", "Ek is môre weer hier. Sien jou dan!", "", nil},
		{"English after Afrikaans", "Ek is môre weer hier. The build is broken.", "The build is broken.", []string{"The build is broken."}},
		{"English before Afrikaans", "The build is broken.\nEk is môre weer hier.", "The build is broken.", []string{"The build is broken."}},
		{"English between Afrikaans", "Baie dankie! The build is broken. Ek kyk nou.", "The build is broken.", []string{"The build is broken."}},
		{"English message", "The braai is lekker.", "The braai is lekker.", []string{"The braai is lekker."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, store := &markEachWord{}, &fakeStore{}
			svc := NewService(fakePB{}, []Corrector{engine}, nil, store, "m", fastPolicy())
			svc.SetSkipAfrikaansSentences(true)
			svc.SetSentenceCache(16)

			for range 2 { // the second request uses the sentence cache
				got, err := svc.Correct(t.Context(), Request{Text: tc.text})
				require.NoError(t, err)
				require.Equal(t, tc.marked, markedWords(tc.text, got.Suggestions))
			}
			for _, text := range engine.texts {
				require.Contains(t, tc.checked, text)
			}
			require.Equal(t, tc.marked != "", store.count > 0, "a message without suggestions is not in the store")

			var frames []Correction
			_, err := svc.CorrectStaged(t.Context(), Request{Text: tc.text}, func(frame Correction) { frames = append(frames, frame) })
			require.NoError(t, err)
			require.NotEmpty(t, frames, "the client must get a frame to remove old marks")
			for _, frame := range frames {
				require.Equal(t, tc.marked, markedWords(tc.text, frame.Suggestions), "preview")
			}
			if tc.marked == "" {
				require.Empty(t, engine.texts, "no engine runs for a message in Afrikaans")
			}
		})
	}
}

func TestAfrikaansSentencesAreCheckedWhenTheSettingIsOff(t *testing.T) {
	t.Parallel()
	text := "Ek is môre weer hier."
	svc := NewService(fakePB{}, []Corrector{&markEachWord{}}, nil, &fakeStore{}, "m", fastPolicy())
	got, err := svc.CorrectStaged(t.Context(), Request{Text: text}, func(frame Correction) {
		require.Equal(t, text, markedWords(text, frame.Suggestions))
	})
	require.NoError(t, err)
	require.Equal(t, text, markedWords(text, got.Suggestions))
}

func TestAfrikaansSentencesDoNotReachTheLLM(t *testing.T) {
	t.Parallel()
	llm := &countingLLM{}
	svc := NewService(fakePB{}, nil, llm, &fakeStore{}, "m", fastPolicy())
	svc.SetSkipAfrikaansSentences(true)
	_, err := svc.Correct(t.Context(), Request{Text: "Ek is môre weer hier. Baie dankie!"})
	require.NoError(t, err)
	require.Zero(t, llm.calls)
}

func TestAfrikaansSentencesAreNotContextForTheLLM(t *testing.T) {
	t.Parallel()
	var prompts []string
	llm := llmFunc(func(_ context.Context, p Prompt) (string, error) {
		prompts = append(prompts, p.User)
		return p.User, nil
	})
	svc := NewService(ctxAwarePB{}, nil, llm, &fakeStore{}, "m", fastPolicy())
	svc.SetSkipAfrikaansSentences(true)
	svc.SetSentenceContext(true)
	svc.SetSentenceCache(16)

	for _, text := range []string{
		"The build is broken. Ek weet nie hoekom nie. The logs are empty.",
		"The build is broken. Ons kyk môre weer. The logs are empty.",
	} {
		_, err := svc.Correct(t.Context(), Request{Text: text})
		require.NoError(t, err)
	}
	// The second message differs only in Afrikaans. Thus it uses the cache.
	require.Len(t, prompts, 2)
	require.Contains(t, prompts[0], "The logs are empty.", "the English neighbor stays in the context")
	require.Contains(t, prompts[1], "The build is broken.")
	for _, prompt := range prompts {
		require.NotContains(t, prompt, "hoekom")
	}
}

func TestSkippedAfrikaansSentenceDoesNotHideAFailedCheck(t *testing.T) {
	t.Parallel()
	failure := errors.New("no backend")
	svc := NewService(fakePB{}, nil, fakeLLM{err: failure}, &fakeStore{}, "m", fastPolicy())
	svc.SetSkipAfrikaansSentences(true)
	_, err := svc.Correct(t.Context(), Request{Text: "Ek is môre weer hier. The build is broken."})
	require.ErrorIs(t, err, failure)
}
