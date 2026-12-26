//go:build cgo && ORT

package gector

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/stretchr/testify/require"
)

func modelDir(t *testing.T) string {
	t.Helper()
	d := os.Getenv("GF_GECTOR_MODEL_DIR")
	if d == "" {
		d = "../../models/gector"
	}
	if _, err := os.Stat(filepath.Join(d, "model.onnx")); err != nil {
		if os.IsNotExist(err) && os.Getenv("CI") != "true" {
			t.Skipf("GECToR model not present at %s", d)
		}
		t.Fatalf("cannot access GECToR model: %v", err)
	}
	return d
}

func TestGECToRWarnsWhenVerbFormVocabularyIsMissing(t *testing.T) {
	if os.Getenv("GF_ORT_LIB_DIR") == "" {
		t.Setenv("GF_ORT_LIB_DIR", "../../native")
	}
	source, err := filepath.Abs(modelDir(t))
	require.NoError(t, err)
	withoutVocab := t.TempDir()
	for _, name := range []string{"config.json", "model.onnx", "tokenizer.json"} {
		require.NoError(t, os.Symlink(filepath.Join(source, name), filepath.Join(withoutVocab, name)))
	}

	var logs bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previousLogger) })

	g, err := New(withoutVocab)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, g.Close()) })

	require.Empty(t, g.vocab)
	require.Contains(t, logs.String(), `"level":"WARN"`)
	require.Contains(t, logs.String(), `"path":"`+filepath.Join(withoutVocab, "verb-form-vocab.txt")+`"`)
	require.Equal(t, 1, bytes.Count(logs.Bytes(), []byte(`"level":"WARN"`)))
}

func TestGECToRCorrectsStructuralErrors(t *testing.T) {
	if os.Getenv("GF_ORT_LIB_DIR") == "" {
		t.Setenv("GF_ORT_LIB_DIR", "../../native")
	}
	g, err := New(modelDir(t))
	require.NoError(t, err)
	defer func() { _ = g.Close() }()

	const in = "I has three cats"
	sugs, err := g.Correct(context.Background(), correction.Request{Text: in})
	require.NoError(t, err)
	require.NotEmpty(t, sugs, "GECToR should produce at least one suggestion for %q", in)
	out := in
	for i := len(sugs) - 1; i >= 0; i-- {
		out = sugs[i].Apply(out)
	}
	require.Equal(t, "I have three cats", out, "GECToR should turn %q into %q", in, "I have three cats")
}

func TestGECToRSuggestionConfidenceFromInference(t *testing.T) {
	if os.Getenv("GF_ORT_LIB_DIR") == "" {
		t.Setenv("GF_ORT_LIB_DIR", "../../native")
	}
	g, err := New(modelDir(t))
	require.NoError(t, err)
	defer func() { _ = g.Close() }()

	const in = "I has three cats"
	sugs, err := g.Correct(context.Background(), correction.Request{Text: in})
	require.NoError(t, err)
	require.NotEmpty(t, sugs)
	allHardcoded := true
	for _, s := range sugs {
		require.Greater(t, s.Confidence, 0.0, "GECToR confidence must be > 0 (was %v on %+v)", s.Confidence, s)
		require.LessOrEqual(t, s.Confidence, 1.0, "GECToR confidence must be <= 1.0 (was %v on %+v)", s.Confidence, s)
		if s.Confidence != 0.9 {
			allHardcoded = false
		}
	}
	require.False(t, allHardcoded, "GECToR confidence is hardcoded 0.9; must come from inference")
}

func TestGECToRSpanByteOffsets(t *testing.T) {
	if os.Getenv("GF_ORT_LIB_DIR") == "" {
		t.Setenv("GF_ORT_LIB_DIR", "../../native")
	}
	g, err := New(modelDir(t))
	require.NoError(t, err)
	defer func() { _ = g.Close() }()

	const in = "He go to school."
	sugs, err := g.Correct(context.Background(), correction.Request{Text: in})
	require.NoError(t, err)
	for _, s := range sugs {
		require.NoError(t, s.Span.Validate(len(in)), "GECToR suggestion has invalid byte span: %+v on %q", s, in)
	}
}

func TestGECToRAppliesVerbFormTransform(t *testing.T) {
	// Spike FINDINGS.md §3 documents two verb-form inputs that the model
	// EMITS a $TRANSFORM_VERB_* tag for but the spike could not APPLY (no
	// vocab). Of those two, "I seen it yesterday." (VBN -> VBD on "seen"
	// -> "saw") is the one the model actually fires for in this build: the
	// argmax label for "seen" is $TRANSFORM_VERB_VBN_VBD. The other
	// ("He go to school every day." -> "goes") the model marks $KEEP at
	// 0.635 confidence, so the argmax path produces no suggestion (which
	// is the model's correct decision; an LLM escalation would handle it).
	//
	// With verb-form-vocab.txt loaded, the decoder must apply the
	// $TRANSFORM_VERB_VBN_VBD tag on "seen" -> "saw".
	if os.Getenv("GF_ORT_LIB_DIR") == "" {
		t.Setenv("GF_ORT_LIB_DIR", "../../native")
	}
	g, err := New(modelDir(t))
	require.NoError(t, err)
	defer func() { _ = g.Close() }()

	const in = "I seen it yesterday."
	sugs, err := g.Correct(context.Background(), correction.Request{Text: in})
	require.NoError(t, err)
	require.NotEmpty(t, sugs, "GECToR should fire $TRANSFORM_VERB_VBN_VBD on 'seen' in %q", in)
	out := in
	for i := len(sugs) - 1; i >= 0; i-- {
		out = sugs[i].Apply(out)
	}
	require.Equal(t, "I saw it yesterday.", out, "GECToR should turn %q into %q with the verb-form vocab loaded", in, "I saw it yesterday.")
}

func TestGECToRLowMemoryGivesTheSameSuggestions(t *testing.T) {
	if os.Getenv("GF_ORT_LIB_DIR") == "" {
		t.Setenv("GF_ORT_LIB_DIR", "../../native")
	}
	source, err := filepath.Abs(modelDir(t))
	require.NoError(t, err)
	dir := t.TempDir()
	for _, name := range []string{"config.json", "model.onnx", "tokenizer.json", "verb-form-vocab.txt"} {
		require.NoError(t, os.Symlink(filepath.Join(source, name), filepath.Join(dir, name)))
	}
	suggest := func(opts Options) [][]correction.Suggestion {
		g, err := NewWithOptions(dir, opts)
		require.NoError(t, err)
		defer func() { require.NoError(t, g.Close()) }()
		var all [][]correction.Suggestion
		for _, text := range []string{"I has three cats", "She see the bird yesterday .", "This is correct."} {
			suggestions, err := g.Correct(context.Background(), correction.Request{Text: text})
			require.NoError(t, err)
			for i := range suggestions {
				suggestions[i].Confidence = 0 // The CPU kernels can round differently.
			}
			all = append(all, suggestions)
		}
		return all
	}

	want := suggest(Options{})
	require.NotEmpty(t, want[0])
	require.Empty(t, selectModelFile(dir, true), "without mapped files, the usual model file is necessary")
	require.Equal(t, want, suggest(Options{LowMemory: true}))

	require.NoError(t, WriteMappedModel(filepath.Join(dir, modelFile), dir))
	require.Equal(t, mappedModelFile, selectModelFile(dir, true))
	require.Equal(t, want, suggest(Options{LowMemory: true}))
	require.Equal(t, modelFile, selectModelFile(dir, false))
	require.Equal(t, want, suggest(Options{}))

	var logs bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previousLogger) })
	before, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Truncate(filepath.Join(dir, mappedDataFile), 1<<20))
	require.Equal(t, want, suggest(Options{LowMemory: true}), "with a short data file, the usual model file is necessary")
	require.Contains(t, logs.String(), "cannot load the mapped weights")
	after, err := os.Getwd()
	require.NoError(t, err)
	require.Equal(t, before, after, "a model that does not load must not change the working directory")

	require.NoError(t, os.Remove(filepath.Join(dir, mappedDataFile)))
	require.Equal(t, want, suggest(Options{LowMemory: true}), "without the data file, the usual model file is necessary")
}

func TestGECToRSplitContractions(t *testing.T) {
	if os.Getenv("GF_ORT_LIB_DIR") == "" {
		t.Setenv("GF_ORT_LIB_DIR", "../../native")
	}
	g, err := New(modelDir(t))
	require.NoError(t, err)
	defer func() { _ = g.Close() }()
	g.SetSplitContractions(true)

	for _, tc := range []struct{ in, want string }{
		{"We didn't buy it.", "We didn't buy it."},
		{"But I think I'll go, and I'm happy.", "But I think I'll go, and I'm happy."},
		{"The server don't respond.", "The server doesn't respond."},
		{"She weren't at home.", "She wasn't at home."},
		{"She weren’t at home.", "She wasn’t at home."},
		{"We didn’t found the bug, and it’s bad.", "We didn’t find the bug, and it’s bad."},
		{"I don't knows him, but he don't seem nice.", "I don't know him, but he doesn't seem nice."},
		{"They wasn't at home, but we weren't", "They weren't at home, but we weren't"},
	} {
		sugs, err := g.Correct(context.Background(), correction.Request{Text: tc.in})
		require.NoError(t, err)
		require.Equal(t, tc.want, applyInReverse(tc.in, sugs))
	}
}
