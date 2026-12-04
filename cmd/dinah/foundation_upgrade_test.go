package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"studio/internal/foundation"
)

// longTempDir is a temporary folder under its resolved name. The offline upgrade
// refuses a profile path that differs from its resolved form, and a hosted
// Windows runner's temporary folder is given by an 8.3 short name that
// resolves to a different spelling.
func longTempDir(t *testing.T) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func offlineUpgradeFixture(t *testing.T) string {
	t.Helper()
	root := longTempDir(t)
	if err := os.WriteFile(filepath.Join(root, foundation.MarkerName), []byte(`{"format":"dinah-foundation","version":4}`), 0600); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join("..", "..", "internal", "foundation", "testdata", "schema-v4.sql"))
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "foundation.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestOfflineUpgradeHelperRequiresConfirmationAndRefusesKnownWriters(t *testing.T) {
	root := offlineUpgradeFixture(t)
	queried := false
	deps := foundationUpgradeDeps{writers: func(context.Context, string) ([]upgradeWriter, error) {
		queried = true
		return []upgradeWriter{{Name: "invented-writer.exe", PID: 123}}, nil
	}}
	if err := foundationUpgrade(t.Context(), []string{"--profile", root}, io.Discard, deps); err == nil || queried {
		t.Fatal("missing operator confirmation did not refuse before inspection", err)
	}
	if err := foundationUpgrade(t.Context(), []string{"--profile", root, "--confirmed-offline"}, io.Discard, deps); err == nil {
		t.Fatal("known writer accepted")
	}
	deps.writers = func(context.Context, string) ([]upgradeWriter, error) {
		return nil, errors.New("invented inspection failure")
	}
	if err := foundationUpgrade(t.Context(), []string{"--profile", root, "--confirmed-offline"}, io.Discard, deps); err == nil {
		t.Fatal("inspection failure accepted")
	}
	marker, err := os.ReadFile(filepath.Join(root, foundation.MarkerName))
	if err != nil || string(marker) != `{"format":"dinah-foundation","version":4}` {
		t.Fatal("refusal mutated profile", string(marker), err)
	}
	deps.writers = func(context.Context, string) ([]upgradeWriter, error) { return nil, nil }
	if err = foundationUpgrade(t.Context(), []string{"--profile", root, "--confirmed-offline"}, io.Discard, deps); err != nil {
		t.Fatal(err)
	}
	s, err := foundation.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
}

func TestOfflineUpgradeProcessInspectionUsesOnlySyntheticFacts(t *testing.T) {
	root := t.TempDir()
	fake := `function Get-CimInstance {
[pscustomobject]@{Name='dinah-desktop.exe';ProcessId=41001;CommandLine=''}
[pscustomobject]@{Name='invented-worker.exe';ProcessId=41002;CommandLine=('--state-dir '+$env:DINAH_UPGRADE_TARGET)}
[pscustomobject]@{Name='unrelated.exe';ProcessId=41003;CommandLine='unrelated'}
}
`
	writers, err := runUpgradeProcessQuery(t.Context(), root, fake+upgradeProcessQuery)
	if err != nil || len(writers) != 2 {
		t.Fatal(writers, err)
	}
	if _, err = runUpgradeProcessQuery(t.Context(), root, `function Get-CimInstance { throw 'invented denial' };`+upgradeProcessQuery); err == nil {
		t.Fatal("failed census accepted")
	}
	if _, err = runUpgradeProcessQuery(t.Context(), root, `function Get-CimInstance { };`+upgradeProcessQuery); err == nil {
		t.Fatal("empty census accepted")
	}
}
