//go:build cgo && ORT

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/grammarforge/bridge/internal/config"
	"github.com/grammarforge/bridge/internal/gector"
	"github.com/grammarforge/bridge/internal/harperffi"
	"github.com/stretchr/testify/require"
)

func TestBuildFastPathLoadsGECToR(t *testing.T) {
	modelDir := os.Getenv("GF_GECTOR_MODEL_DIR")
	if modelDir == "" {
		modelDir = "../../models/gector"
	}
	if _, err := os.Stat(filepath.Join(modelDir, "model.onnx")); err != nil {
		if os.IsNotExist(err) && os.Getenv("CI") != "true" {
			t.Skipf("GECToR model not present at %s", modelDir)
		}
		require.NoError(t, err)
	}

	fast, cleanup := buildFastPath(config.Config{GECToRModelDir: modelDir})
	t.Cleanup(cleanup)
	require.Len(t, fast, 1, "fast path must load GECToR with the configured runtime")
	require.IsType(t, &gector.GECToR{}, fast[0])
}

func TestBuildFastPathKeepsHarperWithoutGECToR(t *testing.T) {
	cfg := config.Config{
		HarperEnabled:  true,
		GECToRModelDir: filepath.Join(t.TempDir(), "missing"),
	}
	fast, cleanup := buildFastPath(cfg)
	t.Cleanup(cleanup)
	require.Len(t, fast, 1)
	harper, ok := fast[0].(*harperffi.Harper)
	require.True(t, ok)
	t.Cleanup(harper.Close)
}
