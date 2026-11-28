//go:build cgo && ORT

package gector

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPastParticipleLookupUsesVocabularyTargets(t *testing.T) {
	t.Parallel()
	model := GECToR{vocab: VerbVocab{
		"Go":  {"VB_VBN": "Gone", "VB_VBD": "went"},
		"eat": {"VB_VBN": "eaten", "VB_VBG": "eating"},
	}}
	lookup := model.PastParticipleLookup()
	require.True(t, lookup("gone"))
	require.True(t, lookup("eaten"))
	require.False(t, lookup("go"))
	require.False(t, lookup("went"))
	require.False(t, lookup("eating"))
	require.False(t, (&GECToR{}).PastParticipleLookup()("gone"))
}
