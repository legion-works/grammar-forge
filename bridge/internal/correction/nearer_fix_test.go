package correction

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNearerFixIsFirst(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, word string
		fixes      []string
		want       []string
	}{
		{"exchange of two letters", "cahce", []string{"chance", "cache", "case"}, []string{"cache", "chance", "case"}},
		{"exchange before one letter too few", "sned", []string{"seed", "sent", "send"}, []string{"send", "seed", "sent"}},
		{"exchange at the end", "withc", []string{"with", "witch"}, []string{"witch", "with"}},
		{"one letter too many", "acan", []string{"again", "can", "ajax"}, []string{"can", "again", "ajax"}},
		{"one letter too few", "subaget", []string{"subset", "subnet", "subagent"}, []string{"subagent", "subset", "subnet"}},
		{"one different letter", "gonfig", []string{"gong", "config"}, []string{"config", "gong"}},
		{"apostrophe", "seagates", []string{"separates", "seagate's"}, []string{"seagate's", "separates"}},
		{"accent", "jalapenyo", []string{"jalopy", "jalapeño"}, []string{"jalopy", "jalapeño"}},
		{"one accent", "senor", []string{"sensory", "señor"}, []string{"señor", "sensory"}},
		{"capital letter", "Cahce", []string{"Chance", "Cache"}, []string{"Cache", "Chance"}},
		{"all capitals", "CAHCE", []string{"Chance", "Cache"}, []string{"CACHE", "CHANCE"}},

		{"first word is an exchange", "sned", []string{"send", "snde"}, []string{"send", "snde"}},
		{"first word has one edit", "voic", []string{"voice", "void"}, []string{"voice", "void"}},
		{"first word has one edit, adjacent key", "moce", []string{"more", "mock", "move"}, []string{"more", "mock", "move"}},
		{"missing apostrophe before one different letter", "dont", []string{"done", "don't", "down"}, []string{"don't", "done", "down"}},
		{"possessive is not a contraction", "aircons", []string{"aircon", "aircon's"}, []string{"aircon", "aircon's"}},
		{"plural possessive is not a contraction", "aircons", []string{"aircon", "aircons'"}, []string{"aircon", "aircons'"}},
		{"only a missing apostrophe", "dont", []string{"don't", "don"}, []string{"don't", "don"}},
		{"only different capital letters", "london", []string{"London", "lonton"}, []string{"London", "lonton"}},
		{"different capital letters in the list", "paris", []string{"parities", "Paris"}, []string{"parities", "Paris"}},
		{"no word with one edit", "aircons", []string{"aprons", "airlocks"}, []string{"aprons", "airlocks"}},
		{"half of an exchange", "abcd", []string{"stop", "axbd"}, []string{"stop", "axbd"}},
		{"two exchanges", "abcd", []string{"stop", "badc"}, []string{"stop", "badc"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			corrector := spellingNoiseCorrector{word: tc.word, rule: "SpellCheck", model: ModelHarper, fixes: tc.fixes}
			svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
			requireStagedFixes(t, svc, Request{Text: "We use " + tc.word + " here."}, tc.want)
		})
	}
}

func TestNearerFixKeepsOtherRulesAndTheUserDictionary(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, rule string
		dictionary userDictionary
		fixes      []string
		want       []string
	}{
		{"other rule", "Typo", nil, []string{"chance", "cache"}, []string{"chance", "cache"}},
		{"user word is first", "SpellCheck", userDictionary{"chance"}, []string{"chance", "cache"}, []string{"chance", "cache"}},
		{"user word is nearer", "SpellCheck", userDictionary{"cahcet"}, []string{"chance", "coach"}, []string{"cahcet", "chance", "coach"}},
	} {
		corrector := spellingNoiseCorrector{word: "cahce", rule: tc.rule, model: ModelHarper, fixes: tc.fixes}
		svc := NewService(fakePB{}, []Corrector{corrector}, nil, &fakeStore{}, "m", fastPolicy())
		svc.SetWordAllowlist(tc.dictionary)
		requireStagedFixes(t, svc, Request{Text: "We use cahce here."}, tc.want)
	}
}

func TestLoggedEditHasTheFirstWordOfTheEngine(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		word                string
		fixes               []string
		replacement, listed string
	}{
		{"cahce", []string{"chance", "cache"}, "cache", "chance"},
		{"cahce", []string{"cache", "chance"}, "cache", ""},
		{"CAHCE", []string{"cache", "chance"}, "CACHE", ""},
		{"CAHCE", []string{"chance", "cache"}, "CACHE", "chance"},
	} {
		store := &fakeStore{}
		corrector := spellingNoiseCorrector{word: tc.word, rule: "SpellCheck", model: ModelHarper, fixes: tc.fixes}
		_, err := NewService(fakePB{}, []Corrector{corrector}, nil, store, "m", fastPolicy()).Correct(t.Context(), Request{Text: "We use " + tc.word + " here."})
		require.NoError(t, err)
		require.Len(t, store.lastEvent.Edits, 1)
		require.Equal(t, tc.replacement, store.lastEvent.Edits[0].Replacement)
		require.Equal(t, tc.listed, store.lastEvent.Edits[0].ListedReplacement)
		require.Equal(t, "We use "+tc.replacement+" here.", store.lastEvent.Suggestion)
	}
}
