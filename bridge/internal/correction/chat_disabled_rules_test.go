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
			"typing error in a heading", "## Task exomplo two",
			[]string{"UseTitleCase"},
			[][3]string{{"Task exomplo two", "UseTitleCase", "Task Exomplo Two"}, {"exomplo", "SpellCheck", "example"}},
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

func newChatSkipCapitalsService(correctors ...Corrector) *Service {
	svc := NewService(fakePB{}, correctors, nil, &fakeStore{}, "m", fastPolicy())
	svc.SetFastPathChatFilters(true)
	svc.SetFastPathChatSkipCapitals(true)
	return svc
}

func TestFastPathChatSkipCapitals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, word, rule, fix string
		model                       Model
		source                      Source
		want                        int
	}{
		{"name in OpenCode", "Ask claude now.", "claude", "OrthographicConsistency", "Claude", ModelHarper, SourceOpenCode, 0},
		{"name in Discord", "Ask claude now.", "claude", "OrthographicConsistency", "Claude", ModelHarper, SourceVencord, 0},
		{"name in the browser", "Ask claude now.", "claude", "OrthographicConsistency", "Claude", ModelHarper, SourceBrowser, 1},
		{"no source", "Ask claude now.", "claude", "OrthographicConsistency", "Claude", ModelHarper, "", 1},
		{"rule that is not known", "Ask claude now.", "claude", "NewRule", "Claude", ModelHarper, SourceOpenCode, 0},
		{"two words", "In south africa now.", "south africa", "Countries", "South Africa", ModelHarper, SourceOpenCode, 0},
		{"spelling edit", "A zigbee lamp.", "zigbee", "SpellCheck", "Zigbee", ModelHarper, SourceOpenCode, 0},
		{"grammar model", "Ask claude now.", "claude", "GECTOR_TRANSFORM_CASE_CAPITAL", "Claude", ModelGECToR, SourceOpenCode, 0},
		{"small letters", "See the Features now.", "Features", "GECTOR_TRANSFORM_CASE_LOWER", "features", ModelGECToR, SourceOpenCode, 0},
		{"two capital letters", "THis works well.", "THis", "OrthographicConsistency", "This", ModelHarper, SourceOpenCode, 1},
		{"two capital letters, grammar model", "THis works well.", "THis", "GECTOR_REPLACE", "This", ModelGECToR, SourceOpenCode, 1},
		{"different letters", "Ask helo now.", "helo", "SpellCheck", "Hello", ModelHarper, SourceOpenCode, 1},
		{"capital letter and a space", "Use the i phone now.", "i phone", "AppleNames", "iPhone", ModelHarper, SourceOpenCode, 1},
		{"spaces", "Two  spaces here.", "  ", "Spaces", " ", ModelHarper, SourceOpenCode, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newChatSkipCapitalsService(spellingNoiseCorrector{word: tc.word, rule: tc.rule, model: tc.model, fixes: []string{tc.fix}})
			requireStagedSuggestions(t, svc, Request{Text: tc.text, Source: tc.source}, tc.want)
			svc.SetFastPathChatSkipCapitals(false)
			requireStagedSuggestions(t, svc, Request{Text: tc.text, Source: tc.source}, 1)
		})
	}
}

// Harper gives "York" and "you" for "york". GECToR does not know names, thus its hidden edit must not hide a spelling edit.
func TestFastPathChatSkipCapitalsHidesTheSpellingEditOfAName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		edit spellingNoiseCorrector
		want []string // fixes that stay
	}{
		{"name of Harper", spellingNoiseCorrector{word: "york", rule: "OrthographicConsistency", model: ModelHarper, fixes: []string{"York"}}, nil},
		{"start of a sentence", spellingNoiseCorrector{word: "york", rule: "SentenceCapitalization", model: ModelHarper, fixes: []string{"York"}}, []string{"you"}},
		{"capital letter of GECToR", spellingNoiseCorrector{word: "york", rule: "GECTOR_TRANSFORM_CASE_CAPITAL", model: ModelGECToR, fixes: []string{"York"}}, []string{"you"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newChatSkipCapitalsService(tc.edit, spellingNoiseCorrector{word: "york", rule: "SpellCheck", model: ModelHarper, fixes: []string{"you"}})
			request := Request{Text: "We moved to york.", Source: SourceOpenCode}
			requireStagedSuggestions(t, svc, request, len(tc.want))
			final, err := svc.Correct(t.Context(), request)
			require.NoError(t, err)
			var fixes []string
			for _, suggestion := range final.Suggestions {
				fixes = append(fixes, suggestion.Replacement)
			}
			require.Equal(t, tc.want, fixes)
		})
	}
}

func TestFastPathChatSkipCapitalsSelectsTheCacheKey(t *testing.T) {
	t.Parallel()
	svc := newChatSkipCapitalsService()
	key := func(source Source) string {
		return svc.sentenceRequestKey(Request{Text: "Ask claude now.", Source: source})
	}
	require.NotEqual(t, key(SourceBrowser), key(SourceOpenCode))
	svc.SetFastPathChatSkipCapitals(false)
	require.Equal(t, key(SourceBrowser), key(SourceOpenCode))
}

func TestFastPathChatFiltersHideEditsOfEmojiCodes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text, word, rule, fix string
		model                       Model
		want                        int
	}{
		{"code at the end", "I am a user :swet", "swet", "SpellCheck", "set", ModelHarper, 0},
		{"code at the start", ":roif", "roif", "SpellCheck", "roof", ModelHarper, 0},
		{"different rule", "It is a box :tire", "tire", "NounVerbSpelling", "tyre", ModelHarper, 0},
		{"grammar model", "I am a user :swet", "swet", "GECTOR_REPLACE", "sweat", ModelGECToR, 0},
		{"edit with the colon", "I am a user :swet", ":swet", "GECTOR_REPLACE", "sweet", ModelGECToR, 0},
		{"edit of the colon", "I am a user :swet", ":", "GECTOR_DELETE", "", ModelGECToR, 0},
		{"code with two colons", "It is :swet: here", "swet", "SpellCheck", "set", ModelHarper, 0},
		{"edit of the last colon", "It is :swet: here", ": here", "GECTOR_REPLACE", " here", ModelGECToR, 0},
		{"second word of the code", "It is :big_swet here", "swet", "GECTOR_REPLACE", "sweat", ModelGECToR, 0},
		{"code with a hyphen", "It is :flag-swet here", "swet", "SpellCheck", "set", ModelHarper, 0},
		{"code directly after a code", "Good :thumbsup::skni-tone-1:", "skni", "SpellCheck", "skin", ModelHarper, 0},
		{"code after a character without width", "Good \ufeff:swet", "swet", "SpellCheck", "set", ModelHarper, 0},
		{"usual colon", "I am a user: swet", "swet", "SpellCheck", "set", ModelHarper, 1},
		{"space after the colon", "I am a user : swet", "swet", "SpellCheck", "set", ModelHarper, 1},
		{"word before the colon", "I am swet: here", "swet", "SpellCheck", "set", ModelHarper, 1},
		{"word after the code", "It is :fire: swet", "swet", "SpellCheck", "set", ModelHarper, 1},
		{"deleted word after a code without the last colon", "That :fire is is great.", " is", "GECTOR_DELETE", "", ModelGECToR, 1},
		{"word before the code", "It is swet :fire:", "swet", "SpellCheck", "set", ModelHarper, 1},
		{"word joined to the code", "It is :fire:swet", "swet", "SpellCheck", "set", ModelHarper, 1},
		{"label", "The note:swet here", "swet", "SpellCheck", "set", ModelHarper, 1},
		{"number after the colon", "At 10 :30 now", "30", "GECTOR_REPLACE", "31", ModelGECToR, 1},
		{"number before the colon", "At 10:swet now", "swet", "SpellCheck", "set", ModelHarper, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(fakePB{}, []Corrector{spellingNoiseCorrector{word: tc.word, rule: tc.rule, model: tc.model, fixes: []string{tc.fix}}}, nil, &fakeStore{}, "m", fastPolicy())
			svc.SetFastPathChatFilters(true)
			requireStagedSuggestions(t, svc, Request{Text: tc.text}, tc.want)
			svc.SetFastPathChatFilters(false)
			requireStagedSuggestions(t, svc, Request{Text: tc.text}, 1)
		})
	}
}
