//go:build cgo

package harperffi

import "github.com/grammarforge/bridge/internal/correction"

// lintKindToCategory maps the harper-core 3.3.0 LintKind keys to /correct categories.
// Grammar suggestions have no category field in JSON.
var lintKindToCategory = map[string]string{
	// spelling
	"Spelling": correction.CategorySpelling,
	"Typo":     correction.CategorySpelling,
	// punctuation
	"Punctuation": correction.CategoryPunctuation,
	// typography
	"Formatting": correction.CategoryTypography,
	// grammar ("") — listed explicitly for greppability
	"Agreement":      correction.CategoryGrammar,
	"BoundaryError":  correction.CategoryGrammar,
	"Capitalization": correction.CategoryGrammar,
	"Eggcorn":        correction.CategoryGrammar,
	"Grammar":        correction.CategoryGrammar,
	"Malapropism":    correction.CategoryGrammar,
	"Miscellaneous":  correction.CategoryGrammar,
	"Nonstandard":    correction.CategoryGrammar,
	"WordOrder":      correction.CategoryGrammar,
	// style
	"Enhancement": correction.CategoryStyle,
	"Readability": correction.CategoryStyle,
	"Redundancy":  correction.CategoryStyle,
	"Regionalism": correction.CategoryStyle,
	"Repetition":  correction.CategoryStyle,
	"Style":       correction.CategoryStyle,
	"Usage":       correction.CategoryStyle,
	"WordChoice":  correction.CategoryStyle,
}

// categoryForLintKind returns the /correct category for a Harper LintKind string
// key. Unmapped/empty kinds return CategoryGrammar ("") so an unexpected kind
// degrades to today's behaviour (grammar, no JSON field), never a wrong label.
func categoryForLintKind(kind string) string {
	if c, ok := lintKindToCategory[kind]; ok {
		return c
	}
	return correction.CategoryGrammar
}
