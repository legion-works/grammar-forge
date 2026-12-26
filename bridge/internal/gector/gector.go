//go:build cgo && ORT

// Package gector runs the GECToR ONNX model in-process via hugot and implements
// correction.Corrector. One hugot Session is held for the process lifetime.
// Build with -tags ORT.
package gector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/grammarforge/bridge/internal/correction"
	"github.com/knights-analytics/hugot"
	"github.com/knights-analytics/hugot/backends"
	"github.com/knights-analytics/hugot/options"
	"github.com/knights-analytics/hugot/pipelines"
	ort "github.com/yalue/onnxruntime_go"
)

// GECToR is a process-wide ONNX Corrector. Build with -tags ORT.
type GECToR struct {
	mu       sync.Mutex
	session  *hugot.Session
	pipeline *pipelines.TokenClassificationPipeline
	vocab    VerbVocab
	// passes is how many inference passes Correct runs (Task 7,
	// GF_GECTOR_PASSES). Set via SetPasses; New leaves it at the default 1.
	passes int
	// splitContractions gives the model "did n't" for "didn't"
	// (GF_GECTOR_SPLIT_CONTRACTIONS). Set via SetSplitContractions.
	splitContractions bool
}

// Options configures the ONNX session.
type Options struct {
	// LowMemory makes ONNX Runtime calculate with the weights in the mapped
	// model file (see mappedModelFile). By default, ONNX Runtime keeps a copy
	// of the weights in the layout of the CPU kernels. That copy makes each
	// inference faster, but it uses more than 300 MB of private memory.
	LowMemory bool
}

const modelFile = "model.onnx"

// selectModelFile gives the name of the model file for hugot. An empty name lets
// hugot use the only model file in the directory. With more than one model file,
// hugot must have a name.
func selectModelFile(modelDir string, lowMemory bool) string {
	_, modelErr := os.Stat(filepath.Join(modelDir, mappedModelFile))
	_, dataErr := os.Stat(filepath.Join(modelDir, mappedDataFile))
	missing := errors.Join(modelErr, dataErr)
	if lowMemory && missing == nil {
		return mappedModelFile
	}
	if lowMemory {
		slog.Warn("gector: no mapped weights; using the usual model file and more memory", "err", missing)
	}
	if modelErr != nil {
		return ""
	}
	return modelFile
}

// New loads the model with the default options.
func New(modelDir string) (*GECToR, error) { return NewWithOptions(modelDir, Options{}) }

// NewWithOptions loads the INT8 ONNX model + tokenizer from modelDir. The ONNX
// runtime library path is taken from $GF_ORT_LIB_DIR (default /usr/local/lib
// for the container image; bridge/native during local dev).
//
// If the mapped files do not load, for example because a write to the disk was
// not complete, it loads the usual model file.
func NewWithOptions(modelDir string, opts Options) (*GECToR, error) {
	name := selectModelFile(modelDir, opts.LowMemory)
	if name != mappedModelFile {
		return load(modelDir, name, opts)
	}
	// hugot changes the working directory while it loads a model. After an error
	// it does not change it back, and modelDir can be a relative path.
	workingDir, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("gector: %w", err)
	}
	g, mappedErr := load(modelDir, name, opts)
	if mappedErr == nil {
		return g, nil
	}
	slog.Warn("gector: cannot load the mapped weights; using the usual model file and more memory", "err", mappedErr)
	if err := os.Chdir(workingDir); err != nil {
		return nil, fmt.Errorf("gector: %w", err)
	}
	return load(modelDir, modelFile, opts)
}

func load(modelDir, name string, opts Options) (*GECToR, error) {
	ortDir := os.Getenv("GF_ORT_LIB_DIR")
	if ortDir == "" {
		ortDir = "/usr/local/lib"
	}
	// hugot has no option for session.disable_prepacking. It creates the ONNX
	// session in NewPipeline from the options that this pointer shows.
	var sessionOptions *options.Options
	keepOptions := func(o *options.Options) error {
		sessionOptions = o
		return nil
	}
	sess, err := hugot.NewORTSession(context.Background(), options.WithOnnxLibraryPath(ortDir), keepOptions)
	if err != nil {
		return nil, fmt.Errorf("hugot session: %w", err)
	}
	if opts.LowMemory {
		if err := skipWeightPacking(sessionOptions); err != nil {
			_ = sess.Destroy()
			return nil, err
		}
	}
	cfg := backends.PipelineConfig[*pipelines.TokenClassificationPipeline]{
		Name:         "gector",
		ModelPath:    modelDir,
		OnnxFilename: name,
		Options: []backends.PipelineOption[*pipelines.TokenClassificationPipeline]{
			pipelines.WithoutAggregation(), // we group subwords ourselves
		},
	}
	pipe, err := hugot.NewPipeline[*pipelines.TokenClassificationPipeline](sess, cfg)
	if err != nil {
		_ = sess.Destroy()
		return nil, fmt.Errorf("gector pipeline: %w", err)
	}
	releaseFreeMemory()
	vocabPath := filepath.Join(modelDir, "verb-form-vocab.txt")
	vocab, err := loadVerbVocab(vocabPath)
	if err != nil {
		slog.Default().Warn("gector verb-form vocabulary unavailable; verb-form corrections disabled",
			"path", vocabPath, "err", err)
		vocab = VerbVocab{}
	}
	return &GECToR{session: sess, pipeline: pipe, vocab: vocab, passes: 1}, nil
}

func skipWeightPacking(o *options.Options) error {
	ortOptions, ok := o.BackendOptions.(*ort.SessionOptions)
	if !ok {
		return fmt.Errorf("hugot session options have type %T, want ONNX Runtime options", o.BackendOptions)
	}
	if err := ortOptions.AddSessionConfigEntry("session.disable_prepacking", "1"); err != nil {
		return fmt.Errorf("disable weight packing: %w", err)
	}
	return nil
}

// Close releases the ONNX session.
func (g *GECToR) Close() error { return g.session.Destroy() }

// Name reports the model tag.
func (g *GECToR) Name() correction.Model { return correction.ModelGECToR }

// SetPasses sets how many GECToR inference passes Correct runs per request
// (Task 7, GF_GECTOR_PASSES). Mirrors the correction.Service Set* setter
// convention (e.g. SetSentenceContext). Never called => passes stays at New's
// default of 1, i.e. today's single-pass behaviour. Values below 1 are
// floored to 1 defensively; config.Load is the source of truth for the
// [1,3] upper clamp (see config.Config.GECToRPasses), so a caller that goes
// through config is already bounded before it reaches here.
func (g *GECToR) SetPasses(n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if n < 1 {
		n = 1
	}
	g.passes = n
}

// SetSplitContractions controls how the model sees a contraction. Its training
// text has "did n't" and "I 'm" as two words. With "didn't" as one word, it
// frequently removes the negation or adds a second pronoun.
func (g *GECToR) SetSplitContractions(split bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.splitContractions = split
}

// identityBack is the starting translator for Correct's pass loop: before
// any extra pass has run, currentText IS req.Text, so a span translates to
// itself.
func identityBack(start, end int) (int, int, bool) { return start, end, true }

// Correct runs one or more GECToR inference passes and returns per-word
// Suggestions, merged across passes and translated back to req.Text
// (original) byte coordinates.
//
// Passes (Task 7, GF_GECTOR_PASSES, default 1): pass 1 is EXACTLY today's
// single-pass behaviour — run the pipeline against req.Text, decode, return.
// With passes==1 (or an empty first-pass result) the extra-pass loop body
// below never runs, so the default is byte-identical to the pre-Task-7
// output. Extra passes (opt-in via SetPasses) re-run the pipeline against
// the text produced by APPLYING the previous passes' suggestions, to catch
// edits GECToR only surfaces once an earlier edit is already in place (e.g.
// an agreement fix that only becomes visible after a verb-form fix is
// applied). Default stays 1 for two reasons: (a) per-edit confidence is
// clearest when every edit is judged against the user's real, unmodified
// text — a pass-2+ edit's softmax score is computed against a sentence the
// user never actually wrote; (b) latency grows roughly linearly with pass
// count (one extra model invocation per pass). The knob exists so the
// recall measurement matrix (GF_GECTOR_PASSES=2/3) can quantify the
// recall/latency/confidence-purity tradeoff before any deploy opts in.
//
// Coordinate invariant: every suggestion this method returns is in req.Text
// (original) byte coordinates — never in an intermediate pass's text
// coordinates. currentText is the text the NEXT pass's pipeline runs
// against (starts as req.Text); backToOriginal translates a byte span in
// currentText back to req.Text coordinates (starts as identityBack). For
// each pass: (1) run the pipeline + decode against currentText — those
// suggestion spans are in CURRENT-text coordinates; (2) translate each
// through backToOriginal into req.Text coordinates for the merged result,
// dropping (and counting) any suggestion whose span has no original
// equivalent — i.e. it falls strictly inside a byte range an earlier pass
// replaced (see remap.go's applyAndTrack); (3) to prepare the NEXT pass,
// apply THIS pass's CURRENT-text-coordinate suggestions — BEFORE
// translation — to currentText via applyAndTrack, then compose
// backToOriginal with the resulting translator. Applying already-translated
// (original-coordinate) suggestions to currentText would silently mix
// coordinate spaces; that is the exact bug this invariant exists to
// prevent. The loop stops early once a pass yields zero suggestions.
//
// Calibration note: later-pass suggestions keep their own softmax
// Confidence, Model: ModelGECToR, and Category like any other suggestion —
// there is no pass-identity dimension in the P2 (model, category)
// calibration bucket scheme (see correction.ConfidenceCalibrator). Adding
// one was considered and rejected: it would fragment an already sparse
// acceptance-signal dataset. This is an accepted, documented limitation —
// a multi-pass edit calibrates in the same bucket as a pass-1 edit of the
// same category.
func (g *GECToR) Correct(ctx context.Context, req correction.Request) ([]correction.Suggestion, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	firstPass, err := g.runPass(ctx, req.Text)
	if err != nil {
		return nil, fmt.Errorf("gector inference: %w", err)
	}
	if g.passes <= 1 || len(firstPass) == 0 {
		return firstPass, nil
	}

	passesOut := [][]correction.Suggestion{firstPass}
	currentText := req.Text
	backToOriginal := identityBack
	// lastSugs holds the most recently decoded pass's suggestions in
	// CURRENT-text coordinates (untranslated) — these, not the translated
	// ones, are what applyAndTrack must consume to build the next pass's
	// text.
	lastSugs := firstPass

	for pass := 2; pass <= g.passes; pass++ {
		// Step 3 (for the previous pass): prepare this pass's currentText
		// and backToOriginal from lastSugs (current-text-coordinate,
		// untranslated).
		nextText, back := applyAndTrack(currentText, lastSugs)
		// Capture the OLD closure in a local FIRST: a closure that
		// referenced backToOriginal directly (the variable being
		// reassigned) would recurse into itself once reassigned.
		previousBack := backToOriginal
		thisBack := back
		backToOriginal = func(s, e int) (int, int, bool) {
			ms, me, ok := thisBack(s, e)
			if !ok {
				return 0, 0, false
			}
			return previousBack(ms, me)
		}
		currentText = nextText

		// Step 1: run the pipeline + decode against currentText.
		sugs, err := g.runPass(ctx, currentText)
		if err != nil {
			return nil, fmt.Errorf("gector inference (pass %d): %w", pass, err)
		}
		if len(sugs) == 0 {
			break
		}

		// Step 2: translate this pass's suggestions into req.Text
		// coordinates, dropping any with no original-text equivalent.
		translated := make([]correction.Suggestion, 0, len(sugs))
		droppedRemapCount := 0
		for _, s := range sugs {
			os, oe, ok := backToOriginal(s.Span.Start, s.Span.End)
			if !ok {
				droppedRemapCount++
				continue
			}
			s.Span = correction.Span{Start: os, End: oe}
			translated = append(translated, s)
		}
		if droppedRemapCount > 0 {
			slog.Default().Debug("gector: pass suggestions dropped (no original-text equivalent)",
				"pass", pass, "count", droppedRemapCount)
		}
		passesOut = append(passesOut, translated)
		lastSugs = sugs
	}

	return mergePasses(passesOut), nil
}

// runPass runs the model one time. The spans are byte offsets in text, also
// when the model gets the text with split contractions.
func (g *GECToR) runPass(ctx context.Context, text string) ([]correction.Suggestion, error) {
	var found []contraction
	if g.splitContractions {
		found = findContractions(text)
	}
	modelText, back := text, identityBack
	if len(found) > 0 {
		modelText, back = splitContractions(text, found)
	}
	out, err := g.pipeline.RunPipeline(ctx, []string{modelText})
	if err != nil {
		return nil, err
	}
	if len(out.Entities) == 0 {
		return nil, nil
	}
	sugs, err := decodeToSuggestions(modelText, out.Entities[0], g.vocab)
	if err != nil || len(found) == 0 {
		return sugs, err
	}
	return joinContractions(modelText, found, sugs, back), nil
}
