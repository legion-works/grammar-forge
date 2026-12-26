package gector

import (
	"strings"
	"testing"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/stretchr/testify/require"
)

func TestSplitContractions(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"negation", "We didn't buy it.", "We did n't buy it."},
		{"irregular negation", "I can't and won't, he shan't.", "I ca n't and wo n't, he sha n't."},
		{"pronouns", "I'm sure they've said he'd come, we'll see, you're late.", "I 'm sure they 've said he 'd come, we 'll see, you 're late."},
		{"possessive", "John's car", "John 's car"},
		{"start and end", "Don't say I didn't", "Do n't say I did n't"},
		{"upper case", "I DON'T KNOW, IT'S OFF", "I DO N'T KNOW, IT 'S OFF"},
		{"curly apostrophe", "I don’t know, it’s off", "I do n't know, it 's off"},
		{"letters before the word", "café’s menu isn’t new", "café 's menu is n't new"},
		{"markdown and link", "**Don't** use [it's](https://example.com)", "**Do n't** use [it 's](https://example.com)"},
		{"quoted", "He said 'I'm done'", "He said 'I 'm done'"},
		{"already split", "We did n't buy it, it 's fine", "We did n't buy it, it 's fine"},
		{"no contraction", "'tis rock 'n' roll of the '90s, James' o'clock", "'tis rock 'n' roll of the '90s, James' o'clock"},
		{"two apostrophes", "I couldn't've, y'all're", "I couldn't've, y'all're"},
		{"identifier", "user's_id and my_user's", "user's_id and my_user's"},
		{"italics", "_I'm_ here", "_I 'm_ here"},
		{"typing error before the negation", "I woundn't go", "I wound n't go"},
		{"no negation", "it't and n't", "it't and n't"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found := findContractions(tc.text)
			split, _ := splitContractions(tc.text, found)
			require.Equal(t, tc.want, split)
			for _, c := range found {
				require.Equal(t, c.host+" "+c.suffix, split[c.splitStart:c.splitEnd()])
				require.Equal(t, c.host, tc.text[c.start:c.hostEnd])
			}
		})
	}
}

// modelEdit is an edit of one word of the split text, as decodeToSuggestions
// makes it: a deletion includes the space before the word.
func modelEdit(t *testing.T, split, word, replacement, ruleID string, confidence float64) correction.Suggestion {
	t.Helper()
	require.Equal(t, 1, strings.Count(split, word), "%q in %q", word, split)
	start := strings.Index(split, word)
	end := start + len(word)
	if replacement == "" && start > 0 && split[start-1] == ' ' {
		start--
	}
	return correction.Suggestion{Span: correction.Span{Start: start, End: end}, Replacement: replacement, RuleID: ruleID, Confidence: confidence}
}

func TestJoinContractions(t *testing.T) {
	type edit struct {
		word, replacement, ruleID string
		confidence                float64
	}
	for _, tc := range []struct {
		name, text string
		edits      []edit
		want       string
	}{
		{"verb before the negation", "He don't like it.", []edit{{"do", "does", "R", 0.9}}, "He doesn't like it."},
		{"curly apostrophe stays", "He don’t like it, it’s bad.", []edit{{"do", "does", "R", 0.9}, {"bad", "poor", "R", 0.8}}, "He doesn’t like it, it’s poor."},
		{"edits after two contractions", "I don’t know if he can’t came.", []edit{{"came", "come", "R", 0.9}}, "I don’t know if he can’t come."},
		{"markdown and link", "**He don’t** like [it’s](https://example.com/bad).", []edit{{"do", "does", "R", 0.9}, {"like", "want", "R", 0.9}, {"bad", "good", "R", 0.9}}, "**He doesn’t** want [it’s](https://example.com/good)."},
		{"other verb before the negation", "He can't see it.", []edit{{"ca", "could", "R", 0.9}}, "He couldn't see it."},
		{"can before the negation is no change", "He can't come.", []edit{{"ca", "can", "R", 0.9}}, "He can't come."},
		{"will becomes won't", "It don't start.", []edit{{"do", "will", "R", 0.9}}, "It won't start."},
		{"capital letter", "Can't you see?", []edit{{"Ca", "Will", "R", 0.9}}, "Won't you see?"},
		{"suffix", "There's two of them.", []edit{{"'s", "'re", "R", 0.9}}, "There're two of them."},
		{"both parts", "They forgot they're keys.", []edit{{"they", "their", "R", 0.9}, {"'re", "", "D", 0.8}}, "They forgot their keys."},
		{"word after the contraction", "I've to the shop.", []edit{{"'ve", "'ve been", "GECTOR_APPEND", 0.9}}, "I've been to the shop."},
		{"negation removed", "We didn't buy it.", []edit{{"n't", "", "D", 0.9}}, "We didn't buy it."},
		{"negation and verb changed", "We didn't buy it.", []edit{{"did", "do", "R", 0.9}, {"n't", "", "D", 0.9}}, "We didn't buy it."},
		{"verb removed", "We can't buy it.", []edit{{"ca", "", "D", 0.9}}, "We can't buy it."},
		{"word that has no negated form", "We don't buy it.", []edit{{"do", "buy", "R", 0.9}}, "We don't buy it."},
		{"word between the parts", "We don't buy it.", []edit{{"do", "do really", "GECTOR_APPEND", 0.9}}, "We don't buy it."},
		{"typing error before the negation", "I woundn't go.", []edit{{"wound", "would", "R", 0.9}}, "I wouldn't go."},
		{"negation added two times", "I don't know.", []edit{{"n't", "n'tn't", "GECTOR_APPEND", 0.9}}, "I don't know."},
		{"second ending added", "I don't know it's so.", []edit{{"'s", "'s'll", "GECTOR_APPEND", 0.9}}, "I don't know it's so."},
		{"comma after the contraction", "If you can't tell me.", []edit{{"n't", "n't,", "GECTOR_APPEND", 0.9}}, "If you can't, tell me."},
		{"new negation", "Will's keys are here.", []edit{{"'s", "n't", "R", 0.9}}, "Will's keys are here."},
		{"wrong pair with 'm", "Here I'm ready.", []edit{{"I", "you", "R", 0.9}}, "Here I'm ready."},
		{"wrong pair with 're", "Then they're late.", []edit{{"they", "it", "R", 0.9}}, "Then they're late."},
		{"wrong pair with 've", "Then they've left.", []edit{{"they", "she", "R", 0.9}}, "Then they've left."},
		{"correct pair", "Then they's left.", []edit{{"'s", "'ve", "R", 0.9}}, "Then they've left."},
		{"capitals, no change", "I WON'T GO.", []edit{{"WO", "WILL", "R", 0.9}}, "I WON'T GO."},
		{"capitals, other verb", "HE DON'T KNOW.", []edit{{"DO", "does", "R", 0.9}}, "HE DOESN'T KNOW."},
		{"initial capital", "Can't you see?", []edit{{"Ca", "could", "R", 0.9}}, "Couldn't you see?"},
		{"pronoun I has no initial capital", "Now I'm late.", []edit{{"I", "we", "R", 0.9}, {"'m", "'re", "R", 0.9}}, "Now we're late."},
		{"case of one part", "I DON'T KNOW.", []edit{{"N'T", "n't", "GECTOR_TRANSFORM_CASE_LOWER", 0.9}}, "I DON'T KNOW."},
		{"case of the word", "Now i'm late.", []edit{{"i", "I", "GECTOR_TRANSFORM_CASE_CAPITAL", 0.9}}, "Now I'm late."},
		{"apostrophe alone", "A teenager's mind.", []edit{{"'s", "'", "GECTOR_TRANSFORM_AGREEMENT_SINGULAR", 0.9}}, "A teenager's mind."},
		{"possessive of a plural", "The adult's minds.", []edit{{"adult", "adults", "GECTOR_TRANSFORM_AGREEMENT_PLURAL", 0.9}, {"'s", "'", "GECTOR_TRANSFORM_AGREEMENT_SINGULAR", 0.9}}, "The adults' minds."},
		{"suffix removed", "I'm come from here.", []edit{{"'m", "", "D", 0.9}}, "I come from here."},
		{"suffix becomes a word", "What's his name then?", []edit{{"'s", "was", "R", 0.9}}, "What was his name then?"},
		{"second subject removed", "Soccer it's great.", []edit{{"it", "", "D", 0.9}, {"'s", "is", "R", 0.9}}, "Soccer is great."},
		{"pronoun removed alone", "Soccer it's great.", []edit{{"it", "", "D", 0.9}}, "Soccer it's great."},
		{"only the tense changes", "He's come home.", []edit{{"'s", "'d", "R", 0.9}}, "He's come home."},
		{"possessive without the suffix edit", "They forgot they're keys.", []edit{{"they", "their", "R", 0.9}}, "They forgot their keys."},
		{"deletion before a contraction", "I really really don't know that’s so.", []edit{{"so", "right", "R", 0.9}}, "I really really don't know that’s right."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found := findContractions(tc.text)
			split, back := splitContractions(tc.text, found)
			var sugs []correction.Suggestion
			for _, e := range tc.edits {
				sugs = append(sugs, modelEdit(t, split, e.word, e.replacement, e.ruleID, e.confidence))
			}
			got := joinContractions(split, found, sugs, back)
			require.Equal(t, tc.want, applyInReverse(tc.text, got))
		})
	}
}

func TestJoinContractionsKeepsAnAppendVisible(t *testing.T) {
	const text = "I haven’t clue"
	found := findContractions(text)
	split, back := splitContractions(text, found)
	got := joinContractions(split, found, []correction.Suggestion{
		modelEdit(t, split, "n't", "n't a", "GECTOR_APPEND", 0.9),
	}, back)
	require.Equal(t, []correction.Suggestion{{
		Span: correction.Span{Start: 2, End: 11}, Replacement: "haven’t a", RuleID: "GECTOR_APPEND", Confidence: 0.9,
	}}, got, "the terse chat filter compares the start of the replacement with the input word")
}

func applyInReverse(text string, sugs []correction.Suggestion) string {
	for i := len(sugs) - 1; i >= 0; i-- {
		text = sugs[i].Apply(text)
	}
	return text
}

func TestJoinContractionsMakesOneEditOfTheFullWord(t *testing.T) {
	const text = "They forgot they’re keys."
	found := findContractions(text)
	split, back := splitContractions(text, found)
	got := joinContractions(split, found, []correction.Suggestion{
		modelEdit(t, split, "they", "those", "GECTOR_REPLACE", 0.9),
		modelEdit(t, split, "'re", "", "GECTOR_DELETE", 0.6),
	}, back)
	require.Equal(t, []correction.Suggestion{{
		Span: correction.Span{Start: 12, End: 21}, Replacement: "those", RuleID: "GECTOR_REPLACE", Confidence: 0.6,
	}}, got, "the lower confidence applies, because one edit without the other is wrong")
}
