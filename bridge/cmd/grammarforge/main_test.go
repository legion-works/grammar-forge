package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/grammarforge/bridge/internal/store"
	"github.com/stretchr/testify/require"
)

func TestStartupRejectsReadOnlyData(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to read-only paths")
	}
	for _, tc := range []struct {
		name  string
		file  string
		error string
	}{
		{"database", "corrections.db", "correction database unavailable"},
		{"dictionary", "user-dict.txt", "user dictionary unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dbPath := filepath.Join(dir, "corrections.db")
			dictionaryPath := filepath.Join(dir, "user-dict.txt")
			db, err := store.Open(dbPath)
			require.NoError(t, err)
			require.NoError(t, db.Close())
			require.NoError(t, os.WriteFile(dictionaryPath, []byte("keep\n"), 0o644))
			blockedPath := filepath.Join(dir, tc.file)
			require.NoError(t, os.Chmod(blockedPath, 0o444))

			t.Setenv("GF_DB_PATH", dbPath)
			t.Setenv("GF_HARPER_USER_DICT", dictionaryPath)
			t.Setenv("GF_TEST_STARTUP_CHILD", "1")
			t.Setenv("GF_GRPC_ADDR", "127.0.0.1:0")
			t.Setenv("GF_REST_ADDR", "127.0.0.1:0")
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStartupProcess$")
			output, err := cmd.CombinedOutput()
			require.NoError(t, ctx.Err(), "%s", output)
			var exit *exec.ExitError
			require.ErrorAs(t, err, &exit)
			require.Equal(t, 1, exit.ExitCode(), "%s", output)
			require.Contains(t, string(output), tc.error)
			require.Contains(t, string(output), blockedPath)
			require.Contains(t, string(output), "README.md#bridge-data-ownership")
			require.NotContains(t, string(output), "server listening")
		})
	}
}

func TestStartupProcess(_ *testing.T) {
	if os.Getenv("GF_TEST_STARTUP_CHILD") == "1" {
		main()
	}
}
