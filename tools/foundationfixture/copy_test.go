//go:build foundationfixtures

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixtureCopyUsesOnlyPrimaryAndPreservesSources(t *testing.T) {
	if _, err := exec.LookPath("pwsh"); err != nil {
		t.Skip("PowerShell is required for the Windows corpus copy helper")
	}
	root := t.TempDir()
	source := filepath.Join(root, "source")
	target := filepath.Join(root, "copy")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	primary := []byte("# Invented primary\n\nαβ😀\n")
	if err := os.WriteFile(filepath.Join(source, "primary.md"), primary, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "alternative.md"), []byte("must not select"), 0600); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{"chats": []any{map[string]any{"file": "primary.md", "bytes": len(primary), "conversation": "alternative.md", "recent": "alternative.md"}}, "skipped": []any{map[string]any{"file": "alternative.md"}}}
	b, _ := json.Marshal(manifest)
	manifestPath := filepath.Join(source, "manifest.json")
	if err := os.WriteFile(manifestPath, b, 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("pwsh", "-NoProfile", "-File", "copy-corpus.ps1", "-SourceRoot", source, "-Manifest", manifestPath, "-Destination", target)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("copy: %v %s", err, out)
	}
	copied, err := os.ReadFile(filepath.Join(target, "primary-0001.md"))
	if err != nil || string(copied) != string(primary) {
		t.Fatal("primary changed", err)
	}
	if _, err = os.Stat(filepath.Join(target, "alternative.md")); !os.IsNotExist(err) {
		t.Fatal("alternative selected")
	}
	original, err := os.ReadFile(filepath.Join(source, "primary.md"))
	if err != nil || string(original) != string(primary) {
		t.Fatal("source changed", err)
	}
	command = exec.Command("pwsh", "-NoProfile", "-File", "copy-corpus.ps1", "-SourceRoot", source, "-Manifest", manifestPath, "-Destination", target)
	if out, err := command.CombinedOutput(); err == nil || !strings.Contains(string(out), "must be empty") {
		t.Fatal("existing evidence was not refused", err)
	}
}

func TestFixtureCommandRejectsPathsOutsideOwnedTemp(t *testing.T) {
	for _, path := range []string{"relative", filepath.VolumeName(os.TempDir()) + string(filepath.Separator), os.TempDir()} {
		if _, err := ownedTempPath(path); err == nil {
			t.Fatal("unsafe path accepted", path)
		}
	}
	if _, err := ownedTempPath(filepath.Join(t.TempDir(), "new-profile")); err != nil {
		t.Fatal(err)
	}
}

func TestFixtureCopyRefusesManifestEscape(t *testing.T) {
	if _, err := exec.LookPath("pwsh"); err != nil {
		t.Skip("PowerShell is required for the corpus copy helper")
	}
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside.md")
	if err := os.WriteFile(outside, []byte("invented outside data"), 0600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(source, "manifest.json")
	if err := os.WriteFile(manifest, []byte(`{"chats":[{"file":"../outside.md"}],"skipped":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("pwsh", "-NoProfile", "-File", "copy-corpus.ps1", "-SourceRoot", source, "-Manifest", manifest, "-Destination", filepath.Join(root, "copy"))
	if out, err := command.CombinedOutput(); err == nil || !strings.Contains(string(out), "escapes") {
		t.Fatal("manifest escape was not refused", err)
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "invented outside data" {
		t.Fatal("outside source changed", err)
	}
}
