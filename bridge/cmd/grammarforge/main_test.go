package main

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
		error string
	}{
		{"database", "correction database unavailable"},
		{"dictionary", "user dictionary unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dbPath := filepath.Join(dir, "corrections.db")
			dictionaryDir := filepath.Join(dir, "dictionary")
			dictionaryPath := filepath.Join(dictionaryDir, "user-dict.txt")
			db, err := store.Open(dbPath)
			require.NoError(t, err)
			require.NoError(t, db.Close())
			require.NoError(t, os.Mkdir(dictionaryDir, 0o700))
			require.NoError(t, os.WriteFile(dictionaryPath, []byte("keep\n"), 0o644))
			blockedPath := dbPath
			if tc.name == "dictionary" {
				blockedPath = dictionaryPath
				require.NoError(t, os.Chmod(dictionaryDir, 0o555))
				t.Cleanup(func() { require.NoError(t, os.Chmod(dictionaryDir, 0o700)) })
			} else {
				require.NoError(t, os.Chmod(dbPath, 0o444))
			}

			output := runRejectedStartup(t, dbPath, dictionaryPath)
			require.Contains(t, output, tc.error)
			require.Contains(t, output, blockedPath)
			require.Contains(t, output, "README.md#bridge-data-ownership")
		})
	}
}

func TestStartupReportsBusyDatabaseWithoutOwnershipHelp(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "corrections.db")
	db, err := store.Open(dbPath)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	writer, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, writer.Close()) })
	conn, err := writer.Conn(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	_, err = conn.ExecContext(t.Context(), "BEGIN IMMEDIATE")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, rollbackErr := conn.ExecContext(context.Background(), "ROLLBACK")
		require.NoError(t, rollbackErr)
	})

	output := runRejectedStartup(t, dbPath, filepath.Join(dir, "user-dict.txt"))
	require.Contains(t, output, "correction database is busy")
	require.Contains(t, output, dbPath)
	require.Contains(t, output, "Stop the other writer and retry")
	require.NotContains(t, output, "README.md#bridge-data-ownership")
}

func TestStartupLogsSettingWarningsAsJSON(t *testing.T) {
	for _, tc := range []struct {
		level string
		info  bool
	}{{"info", true}, {"error", false}} {
		t.Run(tc.level, func(t *testing.T) {
			t.Setenv("GF_LOG_LEVEL", tc.level)
			t.Setenv("GF_GECTOR_MIN_CONFIDENCE", "high")
			t.Setenv("GF_GECTOR_CHAT_MIN_CONFIDENCE", "words=0.9")
			t.Setenv("GF_GECTOR_PASSES", "9")
			t.Setenv("GF_AFRIKAANS_SENTENCES", "off")
			dir := t.TempDir()

			// A directory is not a database, so the bridge stops after the first log lines.
			output := runRejectedStartup(t, dir, filepath.Join(dir, "user-dict.txt"))

			require.Regexp(t, `(?m)^\{.*"level":"WARN".*"setting":"GF_GECTOR_MIN_CONFIDENCE"`, output)
			require.Regexp(t, `(?m)^\{.*"level":"WARN".*"setting":"GF_GECTOR_CHAT_MIN_CONFIDENCE"`, output)
			require.Regexp(t, `(?m)^\{.*"level":"WARN","msg":"GF_GECTOR_PASSES out of range`, output)
			require.Regexp(t, `(?m)^\{.*"level":"WARN","msg":"GF_AFRIKAANS_SENTENCES must be skip or check`, output)
			require.Contains(t, output, `"level":"ERROR"`)
			require.Equal(t, tc.info, strings.Contains(output, `"level":"INFO"`), "%s", output)
		})
	}
}

func TestStartupRejectsNegativeAutoVocabularySettings(t *testing.T) {
	for _, setting := range []string{"GF_AUTO_VOCABULARY_MIN_FLAGS", "GF_AUTO_VOCABULARY_MIN_IGNORED"} {
		t.Run(setting, func(t *testing.T) {
			t.Setenv(setting, "-1")
			dir := t.TempDir()
			output := runRejectedStartup(t, filepath.Join(dir, "corrections.db"), filepath.Join(dir, "user-dict.txt"))
			require.Contains(t, output, setting+" must not be negative")
			require.NotContains(t, output, "starting grammarforge bridge")
		})
	}
}

func runRejectedStartup(t *testing.T, dbPath, dictionaryPath string) string {
	t.Helper()
	t.Setenv("GF_DB_PATH", dbPath)
	t.Setenv("GF_HARPER_USER_DICT", dictionaryPath)
	t.Setenv("GF_TEST_STARTUP_CHILD", "1")
	t.Setenv("GF_GRPC_ADDR", "invalid-address")
	t.Setenv("GF_REST_ADDR", "invalid-address")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStartupProcess$")
	output, err := cmd.CombinedOutput()
	require.NoError(t, ctx.Err(), "%s", output)
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode(), "%s", output)
	require.NotContains(t, string(output), "server listening")
	return string(output)
}

func TestStartupProcess(_ *testing.T) {
	if os.Getenv("GF_TEST_STARTUP_CHILD") == "1" {
		main()
	}
}
