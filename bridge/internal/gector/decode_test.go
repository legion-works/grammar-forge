//go:build cgo && ORT

package gector

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/knights-analytics/hugot/pipelines"
	"github.com/stretchr/testify/require"
)

// ent is a terse constructor for a synthetic per-subword GECToR entity. The
// Word carries the Ġ (U+0120) leader exactly as the hugot tokenizer emits it;
// Start/End are BYTE offsets into the original text (the tokenizer includes the
// leading space in a leadered, non-sentence-initial token's span).
func ent(word, tag string, start, end uint, score float32) pipelines.Entity {
	return pipelines.Entity{Word: word, Entity: tag, Start: start, End: end, Score: score}
}

// applyAll applies suggestions last-to-first (matching the bridge contract) so
// earlier byte offsets stay valid as later spans are replaced.
func applyAll(text string, sugs []correction.Suggestion) string {
	out := text
	for i := len(sugs) - 1; i >= 0; i-- {
		out = sugs[i].Apply(out)
	}
	return out
}

// The tokenizer adds `Ġ` to the first token. The span of this token starts at byte 0.
// This test uses `$REPLACE` because the decoder ignores `$TRANSFORM_CASE_LOWER` at a sentence start.
func TestDecodeSentenceInitialNoSpuriousLeadingSpace(t *testing.T) {
	const text = "Teh cat sat." //nolint:misspell // intentional fixture
	ents := []pipelines.Entity{
		ent("\u0120Teh", "$REPLACE_The", 0, 3, 0.95),
		ent("\u0120cat", "$KEEP", 3, 7, 0.9),
		ent("\u0120sat", "$KEEP", 7, 11, 0.9),
		ent(".", "$KEEP", 11, 12, 0.9),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Len(t, sugs, 1)
	require.Equal(t, correction.Span{Start: 0, End: 3}, sugs[0].Span)
	require.Equal(t, "The", sugs[0].Replacement, "no spurious leading space at position 0")
	require.Equal(t, "GECTOR_REPLACE", sugs[0].RuleID)
	require.Equal(t, "The cat sat.", applyAll(text, sugs))
}

// A space is necessary between the two words.
func TestDecodeAppendInsertsSpace(t *testing.T) {
	const text = "Please listen me carefully."
	ents := []pipelines.Entity{
		ent("\u0120Please", "$KEEP", 0, 6, 0.979),
		ent("\u0120listen", "$APPEND_to", 6, 13, 0.943),
		ent("\u0120me", "$KEEP", 13, 16, 0.966),
		ent("\u0120carefully", "$KEEP", 16, 26, 0.993),
		ent(".", "$KEEP", 26, 27, 0.998),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Len(t, sugs, 1)
	require.Equal(t, correction.Span{Start: 7, End: 13}, sugs[0].Span, "span covers 'listen', not the leading space")
	require.Equal(t, "listen to", sugs[0].Replacement)
	require.Equal(t, "GECTOR_APPEND", sugs[0].RuleID)
	require.Equal(t, "Please listen to me carefully.", applyAll(text, sugs))
}

// The same `$APPEND` tag family can add a word, a punctuation mark, or a
// contraction suffix. A space is necessary only before an appended word.
func TestDecodeAppendPunctuationAndContractionsNoSpace(t *testing.T) {
	cases := []struct {
		name, text, word, tag string
		start, end            uint
		wantRepl, want        string
	}{
		{"word_to", "listen", "listen", "$APPEND_to", 0, 6, "listen to", "listen to"},
		{"contraction_s", "it", "it", "$APPEND_'s", 0, 2, "it's", "it's"},
		{"contraction_nt", "ca", "ca", "$APPEND_n't", 0, 2, "can't", "can't"},
		{"period", "word", "word", "$APPEND_.", 0, 4, "word.", "word."},
		{"comma", "word", "word", "$APPEND_,", 0, 4, "word,", "word,"},
		// mid-sentence: " they" [4,9) normalises to [5,9); contraction attaches.
		{"mid_contraction", "I am they here", "they", "$APPEND_'re", 4, 9, "they're", "I am they're here"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := ent("\u0120"+c.word, c.tag, c.start, c.end, 0.95)
			sugs, err := decodeToSuggestions(c.text, []pipelines.Entity{e}, VerbVocab{})
			require.NoError(t, err)
			require.Len(t, sugs, 1)
			require.Equal(t, c.wantRepl, sugs[0].Replacement)
			require.Equal(t, c.want, applyAll(c.text, sugs))
		})
	}
}

// The tokenizer gives the period its own token without a `Ġ` prefix.
// The replacement span must not include the period. This keeps the period in the text.
func TestDecodeReplacePreservesTrailingPunctuation(t *testing.T) {
	const text = "Give the book to he."
	ents := []pipelines.Entity{
		ent("\u0120Give", "$KEEP", 0, 4, 0.578),
		ent("\u0120the", "$KEEP", 4, 8, 0.984),
		ent("\u0120book", "$KEEP", 8, 13, 0.994),
		ent("\u0120to", "$KEEP", 13, 16, 0.965),
		ent("\u0120he", "$REPLACE_him", 16, 19, 0.948),
		ent(".", "$KEEP", 19, 20, 0.971),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Len(t, sugs, 1, "only 'he'->'him'; the period keeps its own $KEEP tag")
	require.Equal(t, correction.Span{Start: 17, End: 19}, sugs[0].Span)
	require.Equal(t, "him", sugs[0].Replacement)
	require.Equal(t, "Give the book to him.", applyAll(text, sugs))
}

// The tokenizer includes the space before `seen` in the span `[1,6)`.
// The replacement span starts at byte 2 to keep that space.
func TestDecodeMidSentenceTransformCleanSpan(t *testing.T) {
	const text = "I seen it yesterday."
	vocab := VerbVocab{"seen": {"VBN_VBD": "saw"}}
	ents := []pipelines.Entity{
		ent("\u0120I", "$KEEP", 0, 1, 0.992),
		ent("\u0120seen", "$TRANSFORM_VERB_VBN_VBD", 1, 6, 0.907),
		ent("\u0120it", "$KEEP", 6, 9, 0.970),
		ent("\u0120yesterday", "$KEEP", 9, 19, 0.996),
		ent(".", "$KEEP", 19, 20, 0.995),
	}
	sugs, err := decodeToSuggestions(text, ents, vocab)
	require.NoError(t, err)
	require.Len(t, sugs, 1)
	require.Equal(t, correction.Span{Start: 2, End: 6}, sugs[0].Span)
	require.Equal(t, "saw", sugs[0].Replacement)
	require.Equal(t, "GECTOR_TRANSFORM_VERB_VBN_VBD", sugs[0].RuleID)
	require.Equal(t, "I saw it yesterday.", applyAll(text, sugs))
}

// The `$DELETE` span includes the space before the word to prevent a double space.
// A replacement span does not include that space.
func TestDecodeDeleteKeepsLeadingSpaceNoDoubleSpace(t *testing.T) {
	const text = "I really really want"
	ents := []pipelines.Entity{
		ent("\u0120I", "$KEEP", 0, 1, 0.99),
		ent("\u0120really", "$KEEP", 1, 8, 0.99),
		ent("\u0120really", "$DELETE", 8, 15, 0.99),
		ent("\u0120want", "$KEEP", 15, 20, 0.99),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Len(t, sugs, 1)
	require.Equal(t, correction.Span{Start: 8, End: 15}, sugs[0].Span, "delete span keeps the leading space")
	require.Equal(t, "", sugs[0].Replacement)
	require.Equal(t, "GECTOR_DELETE", sugs[0].RuleID)
	require.Equal(t, "I really want", applyAll(text, sugs))
}

// All-$KEEP input produces no suggestions.
func TestDecodeAllKeepNoSuggestions(t *testing.T) {
	const text = "Her and I are good friends."
	ents := []pipelines.Entity{
		ent("\u0120Her", "$KEEP", 0, 3, 0.830),
		ent("\u0120and", "$KEEP", 3, 7, 0.887),
		ent("\u0120I", "$KEEP", 7, 9, 0.980),
		ent("\u0120are", "$KEEP", 9, 13, 0.995),
		ent("\u0120good", "$KEEP", 13, 18, 0.999),
		ent("\u0120friends", "$KEEP", 18, 26, 0.997),
		ent(".", "$KEEP", 26, 27, 0.998),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Empty(t, sugs)
}

// Multi-subword (BPE) words must still merge their alphanumeric continuations
// and apply the first subword's tag to the whole word — only standalone
// punctuation is split off.
func TestDecodeMergesAlphanumericSubwords(t *testing.T) {
	// The tokenizer splits the misspelled word into "Ġintelli" and "gant".
	// The replacement must cover both tokens and keep the period.
	// bytes: v0 e1 r2 y3 _4 i5 n6 t7 e8 l9 l10 i11 g12 a13 n14 t15 .16  (len 17)
	const text = "very intelligant." //nolint:misspell // intentional fixture
	ents := []pipelines.Entity{
		ent("\u0120very", "$KEEP", 0, 4, 0.99),
		ent("\u0120intelli", "$REPLACE_intelligent", 4, 12, 0.95),
		ent("gant", "$KEEP", 12, 16, 0.95),
		ent(".", "$KEEP", 16, 17, 0.99),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Len(t, sugs, 1)
	require.Equal(t, correction.Span{Start: 5, End: 16}, sugs[0].Span, "span covers the whole merged word 'intelligant'")
	require.Equal(t, "intelligent", sugs[0].Replacement)
	require.Equal(t, "very intelligent.", applyAll(text, sugs))
}

// A capital letter is necessary at the start of a sentence.
func TestDecodeSuppressesSentenceInitialCaseLower(t *testing.T) {
	const text = "Me and him went."
	ents := []pipelines.Entity{
		ent("\u0120Me", "$TRANSFORM_CASE_LOWER", 0, 2, 0.882),
		ent("\u0120and", "$KEEP", 2, 6, 0.9),
		ent("\u0120him", "$KEEP", 6, 10, 0.9),
		ent("\u0120went", "$KEEP", 10, 15, 0.9),
		ent(".", "$KEEP", 15, 16, 0.9),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Empty(t, sugs, "sentence-initial CASE_LOWER must be suppressed")
}

// The decoder ignores the tag at a sentence start, but not in the middle of a sentence.
func TestDecodeKeepsMidSentenceCaseLower(t *testing.T) {
	const text = "the Cat sat"
	ents := []pipelines.Entity{
		ent("\u0120the", "$KEEP", 0, 3, 0.9),
		ent("\u0120Cat", "$TRANSFORM_CASE_LOWER", 3, 7, 0.9),
		ent("\u0120sat", "$KEEP", 7, 11, 0.9),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Len(t, sugs, 1)
	require.Equal(t, "cat", sugs[0].Replacement)
	require.Equal(t, "the cat sat", applyAll(text, sugs))
}

// A sentence can start after a period, not only at byte 0.
// The capital letter in `Then` makes the case edit possible without the rule.
func TestDecodeSuppressesCaseLowerAfterSentenceEnd(t *testing.T) {
	const text = "Go now. Then rest."
	ents := []pipelines.Entity{
		ent("\u0120Go", "$KEEP", 0, 2, 0.9),
		ent("\u0120now", "$KEEP", 2, 6, 0.9),
		ent(".", "$KEEP", 6, 7, 0.9),
		ent("\u0120Then", "$TRANSFORM_CASE_LOWER", 7, 12, 0.9),
		ent("\u0120rest", "$KEEP", 12, 17, 0.9),
		ent(".", "$KEEP", 17, 18, 0.9),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Empty(t, sugs, "CASE_LOWER after a sentence end must be suppressed")
}

func TestDecodeAgreementSingular(t *testing.T) {
	// "every weeks" -> "every week"  ("Ġweeks" [11,17) covers " weeks")
	const text = "He runs every weeks"
	ents := []pipelines.Entity{
		ent("\u0120He", "$KEEP", 0, 2, 0.9),
		ent("\u0120runs", "$KEEP", 2, 7, 0.9),
		ent("\u0120every", "$KEEP", 7, 13, 0.9),
		ent("\u0120weeks", "$TRANSFORM_AGREEMENT_SINGULAR", 13, 19, 0.97),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Len(t, sugs, 1)
	require.Equal(t, "week", sugs[0].Replacement)
	require.Equal(t, "He runs every week", applyAll(text, sugs))
}

func TestDecodeAgreementPlural(t *testing.T) {
	// "three cat" -> "three cats"
	const text = "I have three cat"
	ents := []pipelines.Entity{
		ent("\u0120I", "$KEEP", 0, 1, 0.9),
		ent("\u0120have", "$KEEP", 1, 6, 0.9),
		ent("\u0120three", "$KEEP", 6, 12, 0.9),
		ent("\u0120cat", "$TRANSFORM_AGREEMENT_PLURAL", 12, 16, 0.9),
	}
	sugs, err := decodeToSuggestions(text, ents, VerbVocab{})
	require.NoError(t, err)
	require.Len(t, sugs, 1)
	require.Equal(t, "cats", sugs[0].Replacement)
	require.Equal(t, "I have three cats", applyAll(text, sugs))
}

func TestDecodeAgreementIrregularAndUncountable(t *testing.T) {
	// irregular plural: "child" -> "children"
	sugs, err := decodeToSuggestions("one child", []pipelines.Entity{
		ent("\u0120one", "$KEEP", 0, 3, 0.9),
		ent("\u0120child", "$TRANSFORM_AGREEMENT_PLURAL", 3, 9, 0.9),
	}, VerbVocab{})
	require.NoError(t, err)
	require.Len(t, sugs, 1)
	require.Equal(t, "children", sugs[0].Replacement)

	// uncountable: "information" pluralised is unchanged -> no suggestion
	sugs2, err := decodeToSuggestions("the information", []pipelines.Entity{
		ent("\u0120the", "$KEEP", 0, 3, 0.9),
		ent("\u0120information", "$TRANSFORM_AGREEMENT_PLURAL", 3, 15, 0.9),
	}, VerbVocab{})
	require.NoError(t, err)
	require.Empty(t, sugs2, "uncountable noun pluralised is unchanged -> no suggestion")
}

// The model tags each word of the split text. The spans must fit the input text
// after characters with more than one byte and after a line end with two.
func TestDecodeSplitContractionsKeepsSpans(t *testing.T) {
	const text = "🙂 He don’t know.\r\nWe didn’t went 🙂 home."
	found := findContractions(text)
	split, back := splitContractions(text, found)
	require.Equal(t, "🙂 He do n't know.\r\nWe did n't went 🙂 home.", split)

	tags := map[string]string{"do": "$REPLACE_does", "went": "$REPLACE_go", "home": "$APPEND_again"}
	var ents []pipelines.Entity
	end := 0
	for _, word := range []string{"🙂", "He", "do", "n't", "know", ".", "We", "did", "n't", "went", "🙂", "home", "."} {
		start := end + strings.Index(split[end:], word)
		end = start + len(word)
		tag, leader := tags[word], ""
		if tag == "" {
			tag = "$KEEP"
		}
		if start > 0 && split[start-1] == ' ' {
			start, leader = start-1, "\u0120"
		}
		ents = append(ents, ent(leader+word, tag, uint(start), uint(end), 0.9))
	}
	sugs, err := decodeToSuggestions(split, ents, VerbVocab{})
	require.NoError(t, err)
	got := joinContractions(split, found, sugs, back)

	var originals []string
	for _, s := range got {
		originals = append(originals, text[s.Span.Start:s.Span.End])
	}
	require.Equal(t, []string{"don’t", "went", "home"}, originals)
	require.Equal(t, "🙂 He doesn’t know.\r\nWe didn’t go 🙂 home again.", applyInReverse(text, got))
}

// The spans are from the tokenizer of the current model. They do not include the
// space before the word.
func TestDecodeDeleteRemovesOneSpace(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		deleted    []string
		want       string
	}{
		{"before the word", "Put the tea really on the stove.", []string{"really"}, "Put the tea on the stove."},
		{"before a full stop", "Use the car park.", []string{"park"}, "Use the car."},
		{"start of the text", "The both of you.", []string{"The"}, "both of you."},
		{"start of a line", "Hello.\nThe both of you.", []string{"The"}, "Hello.\nboth of you."},
		{"punctuation", "The viewers, are here.", []string{","}, "The viewers are here."},
		{"adjacent words", "It is of all good.", []string{"of", "all"}, "It is good."},
		{"adjacent words at the start", "Of all good things.", []string{"Of", "all"}, "good things."},
		{"characters with more bytes", "Café 🙂 is the good.", []string{"the"}, "Café 🙂 is good."},
		{"before a contraction", "I think so it’s good.", []string{"so"}, "I think it’s good."},
		{"start before a contraction", "So it’s good.", []string{"So"}, "it’s good."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found := findContractions(tc.text)
			split, back := splitContractions(tc.text, found)
			var ents []pipelines.Entity
			end := 0
			for _, word := range regexp.MustCompile(`n't|'\w+|[\pL]+|[^\pL\s]`).FindAllString(split, -1) {
				start := end + strings.Index(split[end:], word)
				leader := ""
				if start > end {
					leader = "\u0120"
				}
				end = start + len(word)
				tag := "$KEEP"
				if slices.Contains(tc.deleted, word) {
					tag = "$DELETE"
				}
				ents = append(ents, ent(leader+word, tag, uint(start), uint(end), 0.9))
			}
			sugs, err := decodeToSuggestions(split, ents, VerbVocab{})
			require.NoError(t, err)
			require.Len(t, sugs, len(tc.deleted))
			require.Equal(t, tc.want, applyInReverse(tc.text, joinContractions(split, found, sugs, back)))
		})
	}
}

// Some tokenizers include the space before the word. Two edits must not contain one space.
func TestDecodeAdjacentDeletionsWithSpacesInTheSpansDoNotOverlap(t *testing.T) {
	const text = "Of all good things."
	sugs, err := decodeToSuggestions(text, []pipelines.Entity{
		ent("Of", "$DELETE", 0, 2, 0.9),
		ent("\u0120all", "$DELETE", 2, 6, 0.9),
		ent("\u0120good", "$KEEP", 6, 11, 0.9),
		ent("\u0120things", "$KEEP", 11, 18, 0.9),
		ent(".", "$KEEP", 18, 19, 0.9),
	}, VerbVocab{})
	require.NoError(t, err)
	require.Len(t, sugs, 2)
	require.LessOrEqual(t, sugs[0].Span.End, sugs[1].Span.Start)
	require.Equal(t, "good things.", applyInReverse(text, sugs))
}
