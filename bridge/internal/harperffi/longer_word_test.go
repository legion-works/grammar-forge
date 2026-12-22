//go:build cgo

package harperffi

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHasLongerWord(t *testing.T) {
	for _, dictionary := range []string{"none", "user"} {
		t.Run(dictionary, func(t *testing.T) {
			opts := Options{IndexWords: true}
			if dictionary == "user" {
				opts.UserDictPath = writeDict(t, "# user words\nQwzxFlorp\nÉclairage\n")
			}
			h := NewWithOptions(opts)
			defer h.Close()
			for prefix, want := range map[string]bool{
				"tomorr":     true,
				"TOMORR":     true,
				"Tomorr":     true,
				"t":          true,
				"taipe":      true,
				"wouldn’":    true,
				"tomorow":    false,
				"tomorrowz":  false,
				"":           false,
				"zzzzqx":     false,
				"qwzxf":      dictionary == "user",
				"qwzxflorp":  false,
				"écLAIRAG":   dictionary == "user",
				"tomorr\n":   false,
				"\ntomorrow": false,
			} {
				require.Equal(t, want, h.HasLongerWord(prefix), "%q", prefix)
			}
		})
	}
}

func TestHasLongerWordWithoutIndex(t *testing.T) {
	h := NewWithOptions(Options{})
	defer h.Close()
	require.False(t, h.HasLongerWord("tomorr"))
}

func TestHasLongerWordAfterUserDictionaryReload(t *testing.T) {
	path := writeDict(t, "# user words\n")
	h := newWithPollInterval(Options{UserDictPath: path, IndexWords: true}, 50*time.Millisecond)
	defer h.Close()
	require.True(t, h.HasLongerWord("tomorr"))
	require.False(t, h.HasLongerWord("qwzxf"))

	require.NoError(t, os.WriteFile(path, []byte("qwzxflorp\n"), 0o600))
	future := time.Now().Add(2 * time.Second)
	require.NoError(t, os.Chtimes(path, future, future))
	require.Eventually(t, func() bool { return h.HasLongerWord("qwzxf") }, 5*time.Second, 50*time.Millisecond)
	require.True(t, h.HasLongerWord("tomorr"))
}

func BenchmarkHasLongerWord(b *testing.B) {
	h := NewWithOptions(Options{IndexWords: true})
	defer h.Close()
	for _, prefix := range []string{"s", "st", "tomorr", "zzzzqx", strings.Repeat("a", 4096)} {
		b.Run(prefix[:min(len(prefix), 8)], func(b *testing.B) {
			for b.Loop() {
				h.HasLongerWord(prefix)
			}
		})
	}
}
