//go:build cgo && ORT

package main

import (
	"path/filepath"
	"testing"

	"github.com/grammarforge/bridge/internal/config"
	"github.com/grammarforge/bridge/internal/harperffi"
	"github.com/stretchr/testify/require"
)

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
