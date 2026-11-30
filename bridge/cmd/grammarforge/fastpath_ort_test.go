//go:build cgo && ORT

package main

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/grammarforge/bridge/internal/config"
	"github.com/grammarforge/bridge/internal/correction"
	"github.com/grammarforge/bridge/internal/harperffi"
	"github.com/stretchr/testify/require"
)

func TestBuildFastPathQuestionVerbAgreementDefaultAndOverride(t *testing.T) {
	for _, tc := range []struct {
		name, disabledRules string
		wantCorrection      bool
	}{
		{name: "default on", wantCorrection: true},
		{name: "explicit disable", disabledRules: "QuestionVerbAgreement"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GF_HARPER_ENABLED", "true")
			t.Setenv("GF_HARPER_DISABLED_RULES", tc.disabledRules)
			t.Setenv("GF_HARPER_ENABLED_RULES", "")
			cfg := config.FromOS()
			cfg.HarperDialect = "american"
			cfg.HarperUserDictPath = ""
			cfg.GECToRModelDir = filepath.Join(t.TempDir(), "missing")
			fast, cleanup := buildFastPath(cfg)
			t.Cleanup(cleanup)
			require.Len(t, fast, 1)
			harper, ok := fast[0].(*harperffi.Harper)
			require.True(t, ok)
			t.Cleanup(harper.Close)

			got, err := harper.Correct(t.Context(), correction.Request{Text: "What are he doing?"})
			require.NoError(t, err)
			var replacements []string
			for _, suggestion := range got {
				if suggestion.RuleID == "QuestionVerbAgreement" {
					replacements = append(replacements, suggestion.Replacement)
				}
			}
			if tc.wantCorrection {
				require.Equal(t, []string{"is"}, replacements, "%+v", got)
			} else {
				require.Empty(t, replacements)
			}
		})
	}
}

func TestBuildFastPathWarnsOncePerUnknownHarperOverride(t *testing.T) {
	var logs bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previousLogger) })

	t.Setenv("GF_HARPER_ENABLED", "true")
	t.Setenv("GF_HARPER_DISABLED_RULES", "UnknownDisable,UnknownDisable,AnA")
	t.Setenv("GF_HARPER_ENABLED_RULES", "UnknownEnable,UnknownEnable,Gonna")
	cfg := config.FromOS()
	cfg.HarperUserDictPath = ""
	cfg.GECToRModelDir = filepath.Join(t.TempDir(), "missing")
	fast, cleanup := buildFastPath(cfg)
	t.Cleanup(cleanup)
	require.Len(t, fast, 1)
	harper, ok := fast[0].(*harperffi.Harper)
	require.True(t, ok)
	t.Cleanup(harper.Close)

	var warnings []string
	for line := range strings.SplitSeq(logs.String(), "\n") {
		_, record, found := strings.Cut(line, " level=")
		if !found || !strings.Contains(record, `msg="unknown Harper rule override"`) {
			continue
		}
		warnings = append(warnings, "level="+record)
		t.Log("level=" + record)
	}
	require.Equal(t, []string{
		`level=WARN msg="unknown Harper rule override" setting=GF_HARPER_DISABLED_RULES rule=UnknownDisable`,
		`level=WARN msg="unknown Harper rule override" setting=GF_HARPER_ENABLED_RULES rule=UnknownEnable`,
	}, warnings)
}
