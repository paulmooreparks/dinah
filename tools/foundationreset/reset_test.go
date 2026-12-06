package foundationreset_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	extension "github.com/paulmooreparks/dinah-extension-go"

	"studio/internal/acp"
	"studio/internal/foundation"
)

type fileEntry struct {
	Mode fs.FileMode
	Size int64
	Hash string
}

func scriptPath(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "scripts", "reset-foundation-profile.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("reset script missing at %s: %v", p, err)
	}
	return p
}

func runScript(t *testing.T, args ...string) (string, error) {
	t.Helper()
	fullArgs := append([]string{"-NoProfile", "-File", scriptPath(t)}, args...)
	cmd := exec.Command("pwsh", fullArgs...)
	acp.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func snapshotDir(t *testing.T, root string) map[string]fileEntry {
	t.Helper()
	out := map[string]fileEntry{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entry := fileEntry{Mode: info.Mode(), Size: info.Size()}
		if info.Mode().IsRegular() {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			h := sha256.New()
			_, copyErr := io.Copy(h, f)
			closeErr := f.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			entry.Hash = hex.EncodeToString(h.Sum(nil))
		}
		out[filepath.ToSlash(rel)] = entry
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func seedInventedProfile(t *testing.T, root, externalWS string) string {
	t.Helper()
	managedFiles := filepath.Join(root, "workspaces", "ws_managed", "files")
	writeFile(t, filepath.Join(managedFiles, "notes", "plan.md"), "# Invented Managed Plan\n")
	writeFile(t, filepath.Join(root, "workspaces", "ws_managed", "runs", "run-1.json"), `{"id":"run-1"}`)
	writeFile(t, filepath.Join(externalWS, "readme.md"), "# External Workspace\n")

	wsDoc := map[string]any{
		"workspaces": []any{
			map[string]any{
				"id":              "ws_managed",
				"mountAlias":      "managed",
				"name":            "Managed Workspace",
				"primarySourceId": "src_1",
				"executionPath":   managedFiles,
				"sources": []any{
					map[string]any{"id": "src_1", "mountAlias": "files", "kind": "local", "name": "Files", "path": managedFiles},
				},
				"pins": []any{
					map[string]any{"kind": "chat", "title": "Old Chat Pin", "session": "chat-old-1"},
					map[string]any{"kind": "team", "title": "Old Team Pin", "team": "team-1"},
					map[string]any{"kind": "resource", "title": "Plan Doc", "itemKind": "markdown"},
				},
			},
			map[string]any{
				"id":              "ws_external",
				"mountAlias":      "external",
				"name":            "External Workspace",
				"primarySourceId": "src_ext",
				"executionPath":   externalWS,
				"sources": []any{
					map[string]any{"id": "src_ext", "mountAlias": "repo", "kind": "local", "name": "Repo", "path": externalWS},
				},
			},
		},
	}
	wsBytes, err := json.MarshalIndent(wsDoc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "workspaces.json"), string(wsBytes))

	writeFile(t, filepath.Join(root, "appearance.json"), `{"version":1,"active":"mineral","skin":"standard","themes":[],"overrides":{}}`)
	writeFile(t, filepath.Join(root, "ui-state.json"), `{"version":1,"values":{"pudl-theme":"dark","workbench-windows":{"open":["chat-1"]},"dinah-draft:chat:c1":"unsent draft","unknown-ui-key":true}}`)
	writeFile(t, filepath.Join(root, "settings.json"), `{
  "approvals": "dinah",
  "defaultProvider": "claude",
  "providerDefaults": {"claude": {"model": "example-model"}},
  "providerExecutables": {"codex": "C:\\tools\\codex.exe"},
  "newWindowMode": "floating",
  "showThinking": true,
  "templates": [{"name": "Brief", "text": "Summarize changes"}],
  "nativeSessions": {"c1": {"nativeId": "nat-1"}},
  "appletGrants": {"C:\\ws": ["dinah.files/read@1"]},
  "sessionOptions": {"c1": {"model": "old"}},
  "busSessions": {"c1": "bus-1"},
  "chatTransfers": {"c1": {"target": "c2"}},
  "chatTransferHistory": [{"target": "c2"}],
  "judgedTitles": {"c1": {"title": "Old"}},
  "hidden": ["c1"],
  "unknownSecretKey": "must-not-copy"
}`)

	seedProgramExtension(t, root)
	writeFile(t, filepath.Join(root, "extensions", "example.ext", "data", "commands.jsonl"), `{"cmd":"excluded"}`)
	writeFile(t, filepath.Join(root, "extensions", ".hosts", "999.json"), `{"pid":999}`)

	syntheticTerm := "^invented-private-token-98765$"
	writeFile(t, filepath.Join(root, "forbidden-terms.txt"), syntheticTerm+"\n")

	// Excluded historical and mutable profile files.
	writeFile(t, filepath.Join(root, "bus.db"), "invented-bus-bytes")
	writeFile(t, filepath.Join(root, "conversations", "c1.json"), `{"old":true}`)
	writeFile(t, filepath.Join(root, "history.db"), "invented-history-db")
	writeFile(t, filepath.Join(root, "history.jsonl"), `{"old":true}`)
	writeFile(t, filepath.Join(root, "history-archives", "a1.json"), `{"archived":true}`)
	writeFile(t, filepath.Join(root, "logs", "dinah.log"), "old log line\n")
	writeFile(t, filepath.Join(root, "notifications.json"), `[]`)
	writeFile(t, filepath.Join(root, "file-access.db"), "grants")
	writeFile(t, filepath.Join(root, "judgements.db"), "judgements")
	writeFile(t, filepath.Join(root, "queues", "q1.json"), `[]`)
	writeFile(t, filepath.Join(root, "recycle", "r1.json"), `{}`)
	writeFile(t, filepath.Join(root, "unknown-dir", "extra.bin"), "unknown")

	return syntheticTerm
}

func TestResetAllowlistExclusionsAndUnchangedBackup(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows PowerShell reset script")
	}
	base := t.TempDir()
	profile := filepath.Join(base, "profile")
	backup := filepath.Join(base, "profile-backup-20261202-182000")
	externalWS := filepath.Join(base, "external-workspace")

	syntheticTerm := seedInventedProfile(t, profile, externalWS)
	beforeProfile := snapshotDir(t, profile)
	beforeExternal := snapshotDir(t, externalWS)

	out, err := runScript(t,
		"-Action", "Reset",
		"-ProfilePath", profile,
		"-BackupPath", backup,
		"-WatchedProcessNames", "dinah-reset-test-sentinel",
	)
	if err != nil {
		t.Fatalf("reset failed: %v\noutput:\n%s", err, out)
	}
	if !strings.Contains(out, "RESET_OK") {
		t.Fatalf("expected RESET_OK in output, got:\n%s", out)
	}
	if strings.Contains(out, syntheticTerm) {
		t.Fatalf("script output leaked private terms content")
	}

	// Backup must be byte-identical to original profile.
	afterBackup := snapshotDir(t, backup)
	if !reflect.DeepEqual(beforeProfile, afterBackup) {
		t.Fatalf("backup differs from original profile")
	}
	// External workspace must remain untouched.
	afterExternal := snapshotDir(t, externalWS)
	if !reflect.DeepEqual(beforeExternal, afterExternal) {
		t.Fatalf("external workspace was modified")
	}

	// Marker must be written with version 5, the current format.
	markerBytes, err := os.ReadFile(filepath.Join(profile, "foundation-format.json"))
	if err != nil {
		t.Fatalf("missing foundation-format.json: %v", err)
	}
	if string(markerBytes) != "{\"format\":\"dinah-foundation\",\"version\":5}\n" {
		t.Fatalf("unexpected marker contents: %q", string(markerBytes))
	}

	// Verify workspaces.json allowlist and pin filtering.
	wsRaw, err := os.ReadFile(filepath.Join(profile, "workspaces.json"))
	if err != nil {
		t.Fatalf("missing workspaces.json: %v", err)
	}
	var wsParsed struct {
		Workspaces []struct {
			ID            string `json:"id"`
			ExecutionPath string `json:"executionPath"`
			Pins          []struct {
				Kind    string `json:"kind"`
				Session string `json:"session"`
			} `json:"pins"`
		} `json:"workspaces"`
	}
	if err := json.Unmarshal(wsRaw, &wsParsed); err != nil {
		t.Fatalf("invalid seeded workspaces.json: %v", err)
	}
	if len(wsParsed.Workspaces) != 2 {
		t.Fatalf("expected 2 workspaces, got %d", len(wsParsed.Workspaces))
	}
	if len(wsParsed.Workspaces[0].Pins) != 1 || wsParsed.Workspaces[0].Pins[0].Kind != "resource" {
		t.Fatalf("expected only resource pin kept, got %+v", wsParsed.Workspaces[0].Pins)
	}
	expectedManaged := filepath.Join(profile, "workspaces", "ws_managed", "files")
	if !strings.EqualFold(wsParsed.Workspaces[0].ExecutionPath, expectedManaged) {
		t.Fatalf("managed executionPath = %q, want %q", wsParsed.Workspaces[0].ExecutionPath, expectedManaged)
	}
	if _, err := os.Stat(filepath.Join(expectedManaged, "notes", "plan.md")); err != nil {
		t.Fatalf("managed document file not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(profile, "workspaces", "ws_managed", "runs")); !os.IsNotExist(err) {
		t.Fatalf("managed runs directory should be excluded")
	}

	// Verify ui-state.json keeps only pudl-theme.
	uiRaw, err := os.ReadFile(filepath.Join(profile, "ui-state.json"))
	if err != nil {
		t.Fatalf("missing ui-state.json: %v", err)
	}
	var uiParsed struct {
		Version int            `json:"version"`
		Values  map[string]any `json:"values"`
	}
	if err := json.Unmarshal(uiRaw, &uiParsed); err != nil {
		t.Fatalf("invalid ui-state.json: %v", err)
	}
	if len(uiParsed.Values) != 1 || uiParsed.Values["pudl-theme"] != "dark" {
		t.Fatalf("unexpected seeded ui-state values: %+v", uiParsed.Values)
	}

	// Verify settings.json allowlist and exclusions.
	settingsRaw, err := os.ReadFile(filepath.Join(profile, "settings.json"))
	if err != nil {
		t.Fatalf("missing settings.json: %v", err)
	}
	var settingsMap map[string]any
	if err := json.Unmarshal(settingsRaw, &settingsMap); err != nil {
		t.Fatalf("invalid settings.json: %v", err)
	}
	for _, want := range []string{"approvals", "defaultProvider", "providerDefaults", "providerExecutables", "newWindowMode", "showThinking", "templates"} {
		if _, ok := settingsMap[want]; !ok {
			t.Fatalf("expected allowlisted setting %q", want)
		}
	}
	for _, forbid := range []string{"nativeSessions", "appletGrants", "sessionOptions", "busSessions", "chatTransfers", "chatTransferHistory", "judgedTitles", "hidden", "unknownSecretKey"} {
		if _, ok := settingsMap[forbid]; ok {
			t.Fatalf("excluded setting %q leaked into fresh profile", forbid)
		}
	}

	// Verify extensions package copied and mutable/host files excluded.
	if _, err := os.Stat(filepath.Join(profile, "extensions", "example.ext", "1.2.3", extension.ManifestFile)); err != nil {
		t.Fatalf("registered extension package not copied: %v", err)
	}
	for _, excluded := range []string{
		filepath.Join("extensions", "example.ext", "data"),
		filepath.Join("extensions", ".hosts"),
		"bus.db",
		"conversations",
		"history.db",
		"history.jsonl",
		"history-archives",
		"logs",
		"notifications.json",
		"file-access.db",
		"judgements.db",
		"queues",
		"recycle",
		"unknown-dir",
	} {
		if _, err := os.Stat(filepath.Join(profile, excluded)); !os.IsNotExist(err) {
			t.Fatalf("excluded path %s leaked into fresh profile", excluded)
		}
	}

	// Verify private terms copied byte-for-byte.
	srcTerms, _ := os.ReadFile(filepath.Join(backup, "forbidden-terms.txt"))
	dstTerms, err := os.ReadFile(filepath.Join(profile, "forbidden-terms.txt"))
	if err != nil || !bytes.Equal(srcTerms, dstTerms) {
		t.Fatalf("forbidden-terms.txt copy mismatch: err=%v", err)
	}
}

func TestResetInterruptedSeedLeavesBackupIntactAndFreshUnmarked(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows PowerShell reset script")
	}
	base := t.TempDir()
	profile := filepath.Join(base, "profile")
	backup := filepath.Join(base, "profile-backup-20261202-182100")
	externalWS := filepath.Join(base, "external-workspace")

	seedInventedProfile(t, profile, externalWS)
	// Corrupt appearance.json so seeding fails after workspaces.json is written.
	writeFile(t, filepath.Join(profile, "appearance.json"), "{broken-json")
	before := snapshotDir(t, profile)

	out, err := runScript(t,
		"-Action", "Reset",
		"-ProfilePath", profile,
		"-BackupPath", backup,
		"-WatchedProcessNames", "dinah-reset-test-sentinel",
	)
	if err == nil {
		t.Fatalf("expected interrupted seed failure, got success:\n%s", out)
	}

	// Backup must remain completely intact.
	afterBackup := snapshotDir(t, backup)
	if !reflect.DeepEqual(before, afterBackup) {
		t.Fatalf("backup was mutated during failed seed")
	}
	// Fresh profile must NOT have foundation-format.json.
	if _, err := os.Stat(filepath.Join(profile, "foundation-format.json")); !os.IsNotExist(err) {
		t.Fatalf("interrupted seed wrote foundation-format.json; fresh profile must stay unmarked")
	}
}

func TestRollbackPreservesFreshAndRestoresBackup(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows PowerShell reset script")
	}
	base := t.TempDir()
	profile := filepath.Join(base, "profile")
	backup := filepath.Join(base, "profile-backup-20261202-182200")
	preservedFresh := filepath.Join(base, "profile-fresh-20261202-182205")
	externalWS := filepath.Join(base, "external-workspace")

	seedInventedProfile(t, profile, externalWS)
	original := snapshotDir(t, profile)

	if out, err := runScript(t,
		"-Action", "Reset",
		"-ProfilePath", profile,
		"-BackupPath", backup,
		"-WatchedProcessNames", "dinah-reset-test-sentinel",
	); err != nil {
		t.Fatalf("reset failed: %v\n%s", err, out)
	}

	// Simulate new fresh-profile state created after reset.
	writeFile(t, filepath.Join(profile, "new-chat-record.txt"), "new fresh chat data")
	freshBeforeRollback := snapshotDir(t, profile)

	out, err := runScript(t,
		"-Action", "Rollback",
		"-ProfilePath", profile,
		"-BackupPath", backup,
		"-PreservedFreshPath", preservedFresh,
		"-WatchedProcessNames", "dinah-reset-test-sentinel",
	)
	if err != nil {
		t.Fatalf("rollback failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "ROLLBACK_OK") {
		t.Fatalf("expected ROLLBACK_OK, got:\n%s", out)
	}

	// Profile must match original backup byte-for-byte.
	restored := snapshotDir(t, profile)
	if !reflect.DeepEqual(original, restored) {
		t.Fatalf("restored profile differs from original backup")
	}
	// Preserved fresh folder must keep all fresh data untouched.
	preserved := snapshotDir(t, preservedFresh)
	if !reflect.DeepEqual(freshBeforeRollback, preserved) {
		t.Fatalf("preserved fresh folder differs from pre-rollback fresh profile")
	}
	// Backup path should have been moved back.
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatalf("backup path still exists after rollback rename")
	}
}

// longTempDir is a temporary folder under its resolved name. The reset script
// matches a running process's command line against the profile path, and a
// hosted Windows runner's temporary folder is given by an 8.3 short name that
// resolves to a different spelling.
func longTempDir(t *testing.T) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestProcessRefusalAndInspectionFailure(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows PowerShell reset script")
	}
	base := longTempDir(t)
	profile := filepath.Join(base, "profile")
	backup := filepath.Join(base, "profile-backup-20261202-182300")
	externalWS := filepath.Join(base, "external-workspace")

	seedInventedProfile(t, profile, externalWS)
	before := snapshotDir(t, profile)

	t.Run("hidden-owned-process-references-profile", func(t *testing.T) {
		holder := exec.Command("pwsh", "-NoProfile", "-Command", "Start-Sleep -Seconds 30 # "+profile)
		acp.HideWindow(holder)
		if err := holder.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if holder.Process != nil {
				_ = holder.Process.Kill()
				_, _ = holder.Process.Wait()
			}
		})
		time.Sleep(300 * time.Millisecond)

		out, err := runScript(t,
			"-Action", "Reset",
			"-ProfilePath", profile,
			"-BackupPath", backup,
			"-WatchedProcessNames", "dinah-reset-test-sentinel",
		)
		if err == nil {
			t.Fatalf("expected process refusal while hidden owner references profile, got:\n%s", out)
		}
		// Script must never kill the running process.
		if holder.ProcessState != nil && holder.ProcessState.Exited() {
			t.Fatalf("reset script stopped the running process")
		}
		if !reflect.DeepEqual(before, snapshotDir(t, profile)) {
			t.Fatalf("profile was mutated on process refusal")
		}
		if _, err := os.Stat(backup); !os.IsNotExist(err) {
			t.Fatalf("backup was created despite process refusal")
		}
	})

	t.Run("inspection-failure-refuses", func(t *testing.T) {
		cmd := exec.Command("pwsh", "-NoProfile", "-Command",
			"& '"+scriptPath(t)+"' -Action Reset -ProfilePath '"+profile+"' -BackupPath '"+backup+"' -WatchedProcessNames 'dinah-reset-test-sentinel' -ProcessQueryScript { throw 'simulated WMI failure' }")
		acp.HideWindow(cmd)
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected inspection-failure refusal, got:\n%s", string(out))
		}
		if !strings.Contains(string(out), "Process inspection failed") {
			t.Fatalf("expected process inspection failure message, got:\n%s", string(out))
		}
		if !reflect.DeepEqual(before, snapshotDir(t, profile)) {
			t.Fatalf("profile was mutated on inspection failure")
		}
	})

	t.Run("empty-watched-list-refuses", func(t *testing.T) {
		cmd := exec.Command("pwsh", "-NoProfile", "-Command",
			"& '"+scriptPath(t)+"' -Action Reset -ProfilePath '"+profile+"' -BackupPath '"+backup+"' -WatchedProcessNames @()")
		acp.HideWindow(cmd)
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected empty WatchedProcessNames refusal, got:\n%s", string(out))
		}
	})

	t.Run("rollback-refuses-while-hidden-process-active", func(t *testing.T) {
		rbBase := longTempDir(t)
		rbProfile := filepath.Join(rbBase, "profile")
		rbBackup := filepath.Join(rbBase, "profile-backup-20261202-182400")
		rbPreserved := filepath.Join(rbBase, "profile-fresh-20261202-182405")
		rbExt := filepath.Join(rbBase, "ext")
		seedInventedProfile(t, rbProfile, rbExt)
		if out, err := runScript(t, "-Action", "Reset", "-ProfilePath", rbProfile, "-BackupPath", rbBackup, "-WatchedProcessNames", "dinah-reset-test-sentinel"); err != nil {
			t.Fatalf("setup reset failed: %v\n%s", err, out)
		}
		freshSnap := snapshotDir(t, rbProfile)
		backupSnap := snapshotDir(t, rbBackup)

		holder := exec.Command("pwsh", "-NoProfile", "-Command", "Start-Sleep -Seconds 30 # "+rbProfile)
		acp.HideWindow(holder)
		if err := holder.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if holder.Process != nil {
				_ = holder.Process.Kill()
				_, _ = holder.Process.Wait()
			}
		})
		time.Sleep(300 * time.Millisecond)

		out, err := runScript(t, "-Action", "Rollback", "-ProfilePath", rbProfile, "-BackupPath", rbBackup, "-PreservedFreshPath", rbPreserved, "-WatchedProcessNames", "dinah-reset-test-sentinel")
		if err == nil {
			t.Fatalf("expected rollback process refusal, got:\n%s", out)
		}
		if !reflect.DeepEqual(freshSnap, snapshotDir(t, rbProfile)) || !reflect.DeepEqual(backupSnap, snapshotDir(t, rbBackup)) {
			t.Fatalf("rollback refusal mutated profile or backup")
		}
		if _, err := os.Stat(rbPreserved); !os.IsNotExist(err) {
			t.Fatalf("rollback refusal created preserved fresh folder")
		}
	})
}

func TestPathAndReparsePointRefusal(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows PowerShell reset script")
	}
	base := t.TempDir()
	profile := filepath.Join(base, "profile")
	externalWS := filepath.Join(base, "external-workspace")
	seedInventedProfile(t, profile, externalWS)

	// Relative path refused.
	if _, err := runScript(t, "-Action", "Reset", "-ProfilePath", "relative\\profile", "-BackupPath", filepath.Join(base, "b1"), "-WatchedProcessNames", "dinah-reset-test-sentinel"); err == nil {
		t.Fatalf("expected relative path refusal")
	}
	// Drive-relative and root-relative paths refused without mutating filesystem.
	beforeDriveRel := snapshotDir(t, profile)
	driveLetter := profile[:2] // e.g. "C:"
	for _, tc := range []struct {
		name   string
		pArg   string
		bArg   string
		runDir string
	}{
		{"drive-relative-profile", driveLetter + "profile", filepath.Join(base, "b-dr1"), base},
		{"drive-relative-backup", profile, driveLetter + "b-dr2", base},
		{"root-relative-backslash-profile", `\profile`, filepath.Join(base, "b-rr1"), base},
		{"root-relative-slash-profile", `/profile`, filepath.Join(base, "b-rr2"), base},
		{"root-relative-backup", profile, `\invented-root-relative-backup`, base},
		{"forward-slash-unc", `//localhost/c$/temp/p`, filepath.Join(base, "b-unc2"), base},
	} {
		cmd := exec.Command("pwsh", "-NoProfile", "-File", scriptPath(t),
			"-Action", "Reset",
			"-ProfilePath", tc.pArg,
			"-BackupPath", tc.bArg,
			"-WatchedProcessNames", "dinah-reset-test-sentinel",
		)
		cmd.Dir = tc.runDir
		acp.HideWindow(cmd)
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("%s: expected refusal, got success:\n%s", tc.name, string(out))
		}
		if !reflect.DeepEqual(beforeDriveRel, snapshotDir(t, profile)) {
			t.Fatalf("%s: profile mutated on refused path", tc.name)
		}
		if _, err := os.Stat(filepath.Join(base, "b-dr1")); !os.IsNotExist(err) {
			t.Fatalf("%s: unexpected backup b-dr1 created", tc.name)
		}
		if _, err := os.Stat(filepath.Join(base, "b-dr2")); !os.IsNotExist(err) {
			t.Fatalf("%s: unexpected backup b-dr2 created", tc.name)
		}
	}
	// Wildcard path refused.
	if _, err := runScript(t, "-Action", "Reset", "-ProfilePath", profile+"*", "-BackupPath", filepath.Join(base, "b2"), "-WatchedProcessNames", "dinah-reset-test-sentinel"); err == nil {
		t.Fatalf("expected wildcard path refusal")
	}
	// UNC path refused.
	if _, err := runScript(t, "-Action", "Reset", "-ProfilePath", `\\localhost\c$\temp\p`, "-BackupPath", filepath.Join(base, "b3"), "-WatchedProcessNames", "dinah-reset-test-sentinel"); err == nil {
		t.Fatalf("expected UNC path refusal")
	}
	// Existing backup refused.
	existingBackup := filepath.Join(base, "existing-backup")
	if err := os.MkdirAll(existingBackup, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := runScript(t, "-Action", "Reset", "-ProfilePath", profile, "-BackupPath", existingBackup, "-WatchedProcessNames", "dinah-reset-test-sentinel"); err == nil {
		t.Fatalf("expected existing backup refusal")
	}
	// Overlapping backup inside profile refused.
	if _, err := runScript(t, "-Action", "Reset", "-ProfilePath", profile, "-BackupPath", filepath.Join(profile, "nested-backup"), "-WatchedProcessNames", "dinah-reset-test-sentinel"); err == nil {
		t.Fatalf("expected overlapping backup refusal")
	}
	// Different volume refused (pick a drive letter different from profile's root).
	otherDrive := `Z:\dinah-reset-cross-volume-backup`
	if strings.HasPrefix(strings.ToUpper(profile), "Z:") {
		otherDrive = `Y:\dinah-reset-cross-volume-backup`
	}
	if _, err := runScript(t, "-Action", "Reset", "-ProfilePath", profile, "-BackupPath", otherDrive, "-WatchedProcessNames", "dinah-reset-test-sentinel"); err == nil {
		t.Fatalf("expected cross-volume backup refusal")
	}

	// Reparse point (junction) as ProfilePath refused before any rename.
	junctionProfile := filepath.Join(base, "profile-junction")
	mk := exec.Command("cmd", "/c", "mklink", "/J", junctionProfile, profile)
	acp.HideWindow(mk)
	if out, err := mk.CombinedOutput(); err != nil {
		t.Fatalf("failed to create test junction: %v\n%s", err, string(out))
	}
	t.Cleanup(func() { _ = os.Remove(junctionProfile) })

	if out, err := runScript(t, "-Action", "Reset", "-ProfilePath", junctionProfile, "-BackupPath", filepath.Join(base, "j-backup"), "-WatchedProcessNames", "dinah-reset-test-sentinel"); err == nil {
		t.Fatalf("expected reparse-point profile refusal, got:\n%s", out)
	}

	// Reparse point inside an allowlisted managed workspace folder fails seed and leaves fresh unmarked.
	nestedBase := t.TempDir()
	nestedProfile := filepath.Join(nestedBase, "profile")
	nestedBackup := filepath.Join(nestedBase, "profile-backup-20261202-182430")
	nestedExt := filepath.Join(nestedBase, "ext")
	nestedTarget := filepath.Join(nestedBase, "outside-target")
	writeFile(t, filepath.Join(nestedTarget, "secret.txt"), "outside")
	seedInventedProfile(t, nestedProfile, nestedExt)
	nestedJunction := filepath.Join(nestedProfile, "workspaces", "ws_managed", "files", "escape-link")
	mk2 := exec.Command("cmd", "/c", "mklink", "/J", nestedJunction, nestedTarget)
	acp.HideWindow(mk2)
	if out, err := mk2.CombinedOutput(); err != nil {
		t.Fatalf("failed to create nested test junction: %v\n%s", err, string(out))
	}
	t.Cleanup(func() {
		_ = os.Remove(nestedJunction)
		_ = os.Remove(filepath.Join(nestedBackup, "workspaces", "ws_managed", "files", "escape-link"))
	})

	if out, err := runScript(t, "-Action", "Reset", "-ProfilePath", nestedProfile, "-BackupPath", nestedBackup, "-WatchedProcessNames", "dinah-reset-test-sentinel"); err == nil {
		t.Fatalf("expected nested reparse-point refusal, got:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(nestedProfile, "foundation-format.json")); !os.IsNotExist(err) {
		t.Fatalf("nested reparse-point failure wrote foundation-format.json")
	}
	if _, err := os.Stat(nestedBackup); err != nil {
		t.Fatalf("backup missing after nested reparse-point refusal: %v", err)
	}
}

// A fresh profile is reset at the current format 5. Format 4 opens only after the
// separately authorized offline upgrade, so a reset that wrote 4 made a profile the
// window refused.
func TestResetProfileOpensAtFormatFiveAndRefusesFormatThree(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("reset script is Windows PowerShell")
	}
	tmp := t.TempDir()
	profile := filepath.Join(tmp, "profile-v5")
	backup := filepath.Join(tmp, "backup-v5")
	externalWS := filepath.Join(tmp, "external-ws")
	seedInventedProfile(t, profile, externalWS)

	// Explicit -MarkerVersion 3 and -MarkerVersion 4 must be refused before any rename or mutation.
	for _, badVer := range []string{"3", "4"} {
		badProfile := filepath.Join(tmp, "profile-bad-"+badVer)
		badBackup := filepath.Join(tmp, "backup-bad-"+badVer)
		seedInventedProfile(t, badProfile, externalWS)
		beforeBad := snapshotDir(t, badProfile)
		if out, err := runScript(t, "-Action", "Reset", "-ProfilePath", badProfile, "-BackupPath", badBackup, "-MarkerVersion", badVer, "-WatchedProcessNames", "dinah-reset-test-sentinel"); err == nil {
			t.Fatalf("expected MarkerVersion=%s refusal, got:\n%s", badVer, out)
		}
		if _, err := os.Stat(badBackup); !os.IsNotExist(err) {
			t.Fatalf("MarkerVersion=%s created backup before refusal", badVer)
		}
		afterBad := snapshotDir(t, badProfile)
		if !reflect.DeepEqual(beforeBad, afterBad) {
			t.Fatalf("MarkerVersion=%s mutated source profile before refusal", badVer)
		}
	}

	out, err := runScript(t, "-Action", "Reset", "-ProfilePath", profile, "-BackupPath", backup, "-WatchedProcessNames", "dinah-reset-test-sentinel")
	if err != nil {
		t.Fatalf("v5 Reset failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "marker_version=5") {
		t.Fatalf("expected marker_version=5 in output, got:\n%s", out)
	}

	// Freshly reset v5 profile must open cleanly through foundation.Open.
	ctx := context.Background()
	store, err := foundation.Open(ctx, profile)
	if err != nil {
		t.Fatalf("foundation.Open failed on freshly reset v5 profile: %v", err)
	}
	_ = store.Close()

	// An older v3 marker must be refused by foundation.Open without conversion or mutation.
	v3Dir := filepath.Join(tmp, "profile-v3")
	writeFile(t, filepath.Join(v3Dir, "foundation-format.json"), "{\"format\":\"dinah-foundation\",\"version\":3}\n")
	beforeV3 := snapshotDir(t, v3Dir)
	if s, err := foundation.Open(ctx, v3Dir); !errors.Is(err, foundation.ErrProfileFormat) {
		if s != nil {
			_ = s.Close()
		}
		t.Fatalf("expected ErrProfileFormat for v3 marker, got %v", err)
	}
	afterV3 := snapshotDir(t, v3Dir)
	if !reflect.DeepEqual(beforeV3, afterV3) {
		t.Fatalf("foundation.Open mutated refused v3 profile")
	}
}
