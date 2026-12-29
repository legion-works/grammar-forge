package correction

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func newChatDisabledRulesService(correctors ...Corrector) *Service {
	svc := NewService(fakePB{}, correctors, nil, &fakeStore{}, "m", fastPolicy())
	svc.SetFastPathChatFilters(true)
	svc.SetHarperChatDisabledRules([]string{"OrthographicConsistency", "Spaces"})
	return svc
}

func TestHarperChatDisabledRules(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, word, rule, fix string
		source                      Source
		want                        int
	}{
		{"name in OpenCode", "Ask claude now.", "claude", "OrthographicConsistency", "Claude", SourceOpenCode, 0},
		{"name in Discord", "Ask claude now.", "claude", "OrthographicConsistency", "Claude", SourceVencord, 0},
		{"name in the browser", "Ask claude now.", "claude", "OrthographicConsistency", "Claude", SourceBrowser, 1},
		{"no source", "Ask claude now.", "claude", "OrthographicConsistency", "Claude", "", 1},
		{"spaces", "Two  spaces here.", "  ", "Spaces", " ", SourceOpenCode, 0},
		{"different rule", "Ask helo now.", "helo", "SpellCheck", "hello", SourceOpenCode, 1},
		{"two capital letters", "THis works well.", "THis", "OrthographicConsistency", "This", SourceOpenCode, 1},
		{"two capital letters in the sentence", "We use THis here.", "THis", "OrthographicConsistency", "this", SourceOpenCode, 1},
		{"two capital letters, different word", "THis works well.", "THis", "OrthographicConsistency", "Those", SourceOpenCode, 0},
		{"two capital letters, different word first", "THis works well.", "THis", "OrthographicConsistency", "Those|This", SourceOpenCode, 0},
		{"two capital letters, more changes", "THis works well.", "THis", "OrthographicConsistency", "THIs", SourceOpenCode, 0},
		{"three capital letters, only small letters", "The OPEnai key works.", "OPEnai", "OrthographicConsistency", "Openai", SourceOpenCode, 0},
		{"three capital letters", "The OPEnai key works.", "OPEnai", "OrthographicConsistency", "OpenAI", SourceOpenCode, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newChatDisabledRulesService(spellingNoiseCorrector{word: tc.word, rule: tc.rule, model: ModelHarper, fixes: strings.Split(tc.fix, "|")})
			requireStagedSuggestions(t, svc, Request{Text: tc.text, Source: tc.source}, tc.want)
		})
	}
}

func TestHarperChatDisabledRulesAlsoHideTheSameGECToREdit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, harperWord, harperFix, word, fix string
		want                                   int
	}{
		{"same change", "claude", "Claude", "claude", "Claude", 0},
		{"same change in a longer edit", "claude on", "Claude on", "claude", "Claude", 0},
		{"different word", "claude", "Claude", "claude", "clause", 1},
		{"different place", "claude", "Claude", "monday", "Monday", 1},
		{"different letter of the word", "Wifi", "WiFi", "Wifi", "wifi", 1},
		{"more letters", "claude", "Claude", "claude", "ClaudE", 1},
		{"hidden edit with a different word", "claude", "Clause", "claude", "Claude", 1},
		{"two capital letters in a longer hidden edit", "THis works", "this works", "THis", "This", 1},
		{"no Harper edit", "absent", "Absent", "claude", "Claude", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newChatDisabledRulesService(
				spellingNoiseCorrector{word: tc.harperWord, rule: "OrthographicConsistency", model: ModelHarper, fixes: []string{tc.harperFix}},
				spellingNoiseCorrector{word: tc.word, rule: "GECTOR_REPLACE", model: ModelGECToR, fixes: []string{tc.fix}},
			)
			requireStagedSuggestions(t, svc, Request{Text: "Ask claude on monday about Wifi. THis works.", Source: SourceOpenCode}, tc.want)
		})
	}
}

func TestHarperChatDisabledRulesKeepGECToREdits(t *testing.T) {
	t.Parallel()
	svc := newChatDisabledRulesService(spellingNoiseCorrector{word: "helo", rule: "Spaces", model: ModelGECToR, fixes: []string{"hello"}})
	requireStagedSuggestions(t, svc, Request{Text: "Ask helo now.", Source: SourceOpenCode}, 1)
}

// After an LLM error, the sentence cache has suggestions that the chat filters read already.
func TestHarperChatDisabledRulesSelectTheCacheKey(t *testing.T) {
	t.Parallel()
	svc := newChatDisabledRulesService()
	key := func(source Source) string {
		return svc.sentenceRequestKey(Request{Text: "Ask claude now.", Source: source})
	}
	require.NotEqual(t, key(SourceBrowser), key(SourceOpenCode))
	require.Equal(t, key(SourceVencord), key(SourceOpenCode))
	svc.SetHarperChatDisabledRules(nil)
	require.Equal(t, key(SourceBrowser), key(SourceOpenCode))
}
