package correction

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type userDictionary []string

func (words userDictionary) Words() []string { return words }

func (words userDictionary) Contains(word string) bool {
	return slices.ContainsFunc(words, func(known string) bool { return strings.EqualFold(known, word) })
}

func requireStagedFixes(t *testing.T, svc *Service, request Request, want []string) {
	t.Helper()
	var previews []Correction
	final, err := svc.CorrectStaged(t.Context(), request, func(preview Correction) { previews = append(previews, preview) })
	require.NoError(t, err)
	require.NotEmpty(t, previews)
	for name, correction := range map[string]Correction{"preview": previews[len(previews)-1], "final response": final} {
		if want == nil {
			require.Empty(t, correction.Suggestions, name)
			continue
		}
		require.Len(t, correction.Suggestions, 1, name)
		require.Equal(t, want, correction.Suggestions[0].Replacements, name)
		require.Equal(t, want[0], correction.Suggestions[0].Replacement, name)
	}
}

func TestUserDictionaryWordIsTheFirstFix(t *testing.T) {
	t.Parallel()
	dictionary := userDictionary{"unifi", "traefik", "Knysna", "gitea", "cudy", "unraid", "websearch", "café", "apple", "apply"}
	for _, tc := range []struct {
		name, word string
		fixes      []string
		want       []string
	}{
		{"nearer than the fixes", "uinifi", []string{"unify", "unfit"}, []string{"unifi", "unify", "unfit"}},
		{"two edits in a long word", "traeefikk", []string{"traffic"}, []string{"traefik", "traffic"}},
		{"nearest user word", "unraod", []string{"unload"}, []string{"unraid", "unload"}},
		{"capital letter of the text", "Uinifi", []string{"Unify"}, []string{"Unifi", "Unify"}},
		{"capital letter of the user word", "knynsa", []string{"known"}, []string{"Knysna", "known"}},
		{"all capitals", "UINIFI", []string{"Unify"}, []string{"UNIFI", "UNIFY"}},
		{"possessive", "uinifi's", []string{"unify's"}, []string{"unifi's", "unify's"}},
		{"missing apostrophe", "traefiks", []string{"traffics"}, []string{"traefik's", "traffics"}},
		{"missing apostrophe, near fix", "giteas", []string{"gites"}, []string{"gitea's", "gites"}},
		{"missing apostrophe, capital letter", "Knysnas", []string{"Known"}, []string{"Knysna's", "Known"}},
		{"possessive in capitals", "UINIFI'S", []string{"Unify's"}, []string{"UNIFI'S", "UNIFY'S"}},
		{"already in the fixes", "uinifi", []string{"unify", "unifi"}, []string{"unifi", "unify"}},
		{"already in the fixes, other capital letters", "uinifi", []string{"unify", "Unifi"}, []string{"unifi", "unify"}},
		{"already in the fixes, same distance", "unifu", []string{"unify", "unifi"}, []string{"unify", "unifi"}},
		{"two user words in the fixes, same distance", "applx", []string{"apply", "apple"}, []string{"apply", "apple"}},
		{"maximum of five", "uinifi", []string{"unify", "a", "b", "c", "d"}, []string{"unifi", "unify", "a", "b", "c"}},

		{"fix with the same distance", "unifu", []string{"unify"}, []string{"unify"}},
		{"far", "sonoff", []string{"snuff"}, []string{"snuff"}},
		{"nearer than the fixes, but far", "grafel", []string{"gravitation"}, []string{"gravitation"}},
		{"fix with an accent", "unifl", []string{"unifé"}, []string{"unifé"}},
		{"short user word", "cudyy", []string{"muddy"}, []string{"muddy"}},
		{"short word", "nif", []string{"nit"}, []string{"nit"}},
		{"missing space", "unra id", []string{"unread"}, []string{"unread"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			corrector := spellingNoiseCorrector{word: tc.word, rule: "SpellCheck", model: ModelHarper, fixes: tc.fixes}
			svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
			svc.SetWordAllowlist(dictionary)
			requireStagedFixes(t, svc, Request{Text: "We use " + tc.word + " here."}, tc.want)
		})
	}
}

func TestUserDictionaryFixKeepsOtherRules(t *testing.T) {
	t.Parallel()
	corrector := spellingNoiseCorrector{word: "uinifi", rule: "OrthographicConsistency", model: ModelHarper, fixes: []string{"unify"}}
	svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
	svc.SetWordAllowlist(userDictionary{"unifi"})
	requireStagedFixes(t, svc, Request{Text: "We use uinifi here."}, []string{"unify"})
}

// The name filter and the filter for distant words hide the word if they do not read the word of the user first.
func TestUserDictionaryFixIsReadByTheSpellingFilters(t *testing.T) {
	t.Parallel()
	for _, word := range []string{"Traeefik", "traeefik"} {
		corrector := spellingNoiseCorrector{word: word, rule: "SpellCheck", model: ModelHarper, fixes: []string{"terrific"}}
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
		svc.SetFastPathSkipNameSpelling(true)
		svc.SetFastPathChatSkipDistantSpelling(true)
		requireStagedSuggestions(t, svc, Request{Text: "We use " + word + " here.", Source: SourceOpenCode}, 0)
		svc.SetWordAllowlist(userDictionary{"traefik"})
		requireStagedSuggestions(t, svc, Request{Text: "We use " + word + " here.", Source: SourceOpenCode}, 1)
	}
}

func TestUserDictionaryFixWinsAgainstLearnedWords(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		word        string
		fixes, want []string
	}{
		{"traefiks", []string{"traffics"}, []string{"traefik's", "traffics"}},
		{"traefikk", []string{"traffic", "traefik"}, []string{"traefik", "traffic"}},
		{"beedees", []string{"beady's", "Beedee's"}, []string{"Beedee's", "beady's"}},
		{"sonoffs", []string{"snuffs"}, nil},
	} {
		corrector := spellingNoiseCorrector{word: tc.word, rule: "SpellCheck", model: ModelHarper, fixes: tc.fixes}
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
		svc.SetWordAllowlist(userDictionary{"traefik", "beedee's"})
		svc.autoVocabulary = &autoVocabulary{words: map[string]struct{}{tc.word: {}}}
		requireStagedFixes(t, svc, Request{Text: "We use " + tc.word + " here."}, tc.want)
	}
}

func TestRejectionReadsTheUserDictionaryFix(t *testing.T) {
	t.Parallel()
	for replacement, want := range map[string]int{"unifi": 0, "unify": 1} {
		store := &fakeSuppressionStore{
			fakeStore: &fakeStore{},
			data:      PersonalizationData{Rejected: []EditPair{{Original: "uinifi", Suggestion: replacement, Count: 3}}},
		}
		suppressor := NewRejectSuppressor(store, time.Minute)
		require.Eventually(t, func() bool {
			return suppressor.Suppressed(t.Context(), "uinifi", replacement)
		}, time.Second, 5*time.Millisecond)
		corrector := spellingNoiseCorrector{word: "uinifi", rule: "SpellCheck", model: ModelHarper, fixes: []string{"unify"}}
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
		svc.SetWordAllowlist(userDictionary{"unifi"})
		svc.SetRejectSuppressor(suppressor)
		final, err := svc.Correct(t.Context(), Request{Text: "We use uinifi here."})
		require.NoError(t, err)
		require.Len(t, final.Suggestions, want, replacement)
	}
}

func TestSpellingFixKeepsCapitals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		word        string
		fixes, want []string
	}{
		{"GADREN", []string{"Garden", "Gardens"}, []string{"GARDEN", "GARDENS"}},
		{"YOUTUBE", []string{"YouTube"}, []string{"YouTube"}},
		{"Gadren", []string{"Garden"}, []string{"Garden"}},
	} {
		corrector := spellingNoiseCorrector{word: tc.word, rule: "SpellCheck", model: ModelHarper, fixes: tc.fixes}
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
		requireStagedFixes(t, svc, Request{Text: "Use " + tc.word + " here."}, tc.want)
	}
}

func TestChatFilterShowsTypoInShoutedText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, word string
		want             int
	}{
		{"between capitals", "USE YOUR BEST MANAUL FOR THIS", "MANAUL", 1},
		{"next sentence", "USE YOUR BEST MANAUL! I DON'T PAY FOR THIS", "MANAUL", 1},
		{"at the end", "READ THE MANAUL", "MANAUL", 1},
		{"at the end with a full stop", "READ THE MANAUL.", "MANAUL", 1},
		{"at the start", "MANAUL IS HERE", "MANAUL", 1},
		{"word of one letter between", "THIS IS A MANAUL", "MANAUL", 1},
		{"line in a longer text", "please read it\nREAD THE MANAUL NOW\nthanks", "MANAUL", 1},

		{"far words in capitals", "READ" + strings.Repeat(" ", 200) + "MANAUL" + strings.Repeat(" ", 200) + "NOW", "MANAUL", 1},
		{"far word in lower case", "READ THE MANAUL" + strings.Repeat(" ", 200) + "today", "MANAUL", 0},
		{"long word that is not all in capitals", "é" + strings.Repeat("X", 200) + " MANAUL NOW", "MANAUL", 0},
		{"quotation mark between two words", "READ THE MANAUL NOW‘today", "MANAUL", 1},
		{"apostrophe near it", "DON'T MANAUL DON’T", "MANAUL", 1},
		{"lower case on two sides", "I read the MANAUL today", "MANAUL", 0},
		{"lower case after it", "WE USE MANAUL for this", "MANAUL", 0},
		{"lower case before it", "we use MANAUL FOR THIS", "MANAUL", 0},
		{"one word near it", "THE MANAUL", "MANAUL", 0},
		{"words of one letter on two sides", "today I MANAUL I said", "MANAUL", 0},
		{"alone", "MANAUL", "MANAUL", 0},
		{"capitals only in other lines", "READ THIS NOW\nMANAUL\nREAD THIS NOW", "MANAUL", 0},
		{"three letters", "USE THE PTY NOW", "PTY", 0},
		{"part of an identifier", "SET MAX_MANAUL NOW", "MANAUL", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			corrector := spellingNoiseCorrector{word: tc.word, rule: "SpellCheck", model: ModelHarper, fixes: []string{"Manual"}}
			svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
			svc.SetFastPathChatFilters(true)
			requireStagedSuggestions(t, svc, Request{Text: tc.text}, tc.want)
		})
	}
}

func TestChatFilterHidesKnownWordInShoutedText(t *testing.T) {
	t.Parallel()
	for word, fixes := range map[string][]string{"JESUS": {"Jesus", "Jeans"}, "LEDS": {"Less", "LEDs"}} {
		corrector := spellingNoiseCorrector{word: word, rule: "SpellCheck", model: ModelHarper, fixes: fixes}
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
		svc.SetFastPathChatFilters(true)
		requireStagedSuggestions(t, svc, Request{Text: "READ THE " + word + " NOW"}, 0)
	}
}

func TestIsNeighbourKey(t *testing.T) {
	t.Parallel()
	for pair, want := range map[string]bool{
		"ty": true, "yt": true, "as": true, "cx": true, "gb": true, "bh": true, "qa": true, "lo": true,
		"ie": false, "tt": false, "qz": false, "a1": false, "éy": false, "bk": false,
	} {
		letters := []rune(pair)
		require.Equal(t, want, IsNeighbourKey(letters[0], letters[1]), pair)
	}
}
