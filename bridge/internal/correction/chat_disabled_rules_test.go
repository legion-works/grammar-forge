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

// Harper gives two edits for "york": "York" and "you". Without the first one, the second one must not appear.
func TestHarperChatDisabledRulesHideTheSpellingEditOfAName(t *testing.T) {
	t.Parallel()
	edit := func(text, word, rule, fix string) Suggestion {
		start := strings.Index(text, word)
		require.GreaterOrEqual(t, start, 0)
		return Suggestion{
			Span: Span{Start: start, End: start + len(word)}, Replacement: fix, Replacements: []string{fix},
			Model: ModelHarper, RuleID: rule, Category: CategorySpelling, Confidence: .95,
		}
	}
	for _, tc := range []struct {
		name, text string
		rules      []string
		edits      [][3]string // word, rule, fix
		want       []string    // fixes that stay
	}{
		{
			"name with a different word", "We moved to york.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"york", "OrthographicConsistency", "York"}, {"york", "SpellCheck", "you"}},
			nil,
		},
		{
			"typing slip that is also a name", "It aws good.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"aws", "OrthographicConsistency", "AWS"}, {"aws", "SpellCheck", "was"}},
			[]string{"was"},
		},
		{
			"missing letter that is also a name", "It came rom him.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"rom", "OrthographicConsistency", "ROM"}, {"rom", "SpellCheck", "from"}},
			[]string{"from"},
		},
		{
			"typing slip with a capital letter", "Btu not now.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"Btu", "OrthographicConsistency", "BTU"}, {"Btu", "SpellCheck", "But"}},
			[]string{"But"},
		},
		{
			"name too long for the distance", "Ask " + strings.Repeat("york", 9) + " now.",
			[]string{"OrthographicConsistency"},
			[][3]string{{strings.Repeat("york", 9), "OrthographicConsistency", strings.Repeat("York", 9)}, {strings.Repeat("york", 9), "SpellCheck", strings.Repeat("york", 9) + "s"}},
			nil,
		},
		{
			"adjacent key that makes a name", "I do this evert day.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"evert", "OrthographicConsistency", "Evert"}, {"evert", "SpellCheck", "every"}},
			[]string{"every"},
		},
		{
			"adjacent key and a different letter", "Ask evwrt now.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"evwrt", "OrthographicConsistency", "Evwrt"}, {"evwrt", "SpellCheck", "every"}},
			nil,
		},
		{
			"adjacent key in a short name", "Ask jon now.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"jon", "OrthographicConsistency", "Jon"}, {"jon", "SpellCheck", "job"}},
			nil,
		},
		{
			"different letter in a name", "Ask terra now.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"terra", "OrthographicConsistency", "Terra"}, {"terra", "SpellCheck", "terry"}},
			nil,
		},
		{
			"part of a name", "Look at google maps.",
			[]string{"GoogleNames"},
			[][3]string{{"google maps", "GoogleNames", "Google Maps"}, {"google", "SpellCheck", "goggle"}},
			nil,
		},
		{
			"name in a spelling edit", "It is a zigbee lamp.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"zigbee", "SpellCheck", "Zigbee"}},
			nil,
		},
		{
			"name in a spelling edit, rule is on", "It is a zigbee lamp.",
			[]string{"SentenceCapitalization"},
			[][3]string{{"zigbee", "SpellCheck", "Zigbee"}},
			[]string{"Zigbee"},
		},
		{
			"typing error at the start of a sentence", "It is good. exomplo two is not.",
			[]string{"SentenceCapitalization", "OrthographicConsistency"},
			[][3]string{{"exomplo", "SentenceCapitalization", "Exomplo"}, {"exomplo", "SpellCheck", "example"}},
			[]string{"example"},
		},
		{
			"two capital letters in a longer hidden edit", "THis works.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"THis works", "OrthographicConsistency", "this works"}, {"THis", "SpellCheck", "This"}},
			[]string{"This"},
		},
		{
			"typing error at a different place", "We moved to york, it is exomplo two.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"york", "OrthographicConsistency", "York"}, {"exomplo", "SpellCheck", "example"}},
			[]string{"example"},
		},
		{
			"two capital letters in a spelling edit", "THis is good.",
			[]string{"OrthographicConsistency"},
			[][3]string{{"THis", "SpellCheck", "This"}},
			[]string{"This"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var edits []Suggestion
			for _, e := range tc.edits {
				edits = append(edits, edit(tc.text, e[0], e[1], e[2]))
			}
			svc := newChatDisabledRulesService(fakeCorrector{name: string(ModelHarper), sugs: edits})
			svc.SetHarperChatDisabledRules(tc.rules)
			var previews []Correction
			final, err := svc.CorrectStaged(t.Context(), Request{Text: tc.text, Source: SourceOpenCode}, func(c Correction) { previews = append(previews, c) })
			require.NoError(t, err)
			require.NotEmpty(t, previews)
			for name, correction := range map[string]Correction{"preview": previews[len(previews)-1], "final response": final} {
				var fixes []string
				for _, suggestion := range correction.Suggestions {
					fixes = append(fixes, suggestion.Replacement)
				}
				require.Equal(t, tc.want, fixes, name)
			}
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
