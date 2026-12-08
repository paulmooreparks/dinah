package templateprep

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"studio/internal/resource/localfs"
)

// A shell that was given a Windows path with its backslashes unquoted drops
// them, and a Unix-style layer on Windows stores the colon as a private-use
// character. The result is an ordinary file in the workspace folder whose
// name looks like a path with missing separators.
func TestAFileNamedFromAMangledWindowsPathIsNotOffered(t *testing.T) {
	dir := t.TempDir()
	mangled := "CUserspaulAppDataLocalTempgap02_att.json"
	if err := os.WriteFile(filepath.Join(dir, mangled), []byte("{}"), 0o600); err != nil {
		t.Skip("this file system does not store the name:", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes", "readme.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	rows, _, err := listCandidates(context.Background(), localfs.Folder{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		switch r.RelativePath {
		case mangled:
			if r.Selectable {
				t.Fatal("a file named from a mangled Windows path is offered")
			}
			if r.Reason != "The name has characters that cannot be shown." {
				t.Fatalf("the reason is %q", r.Reason)
			}
		case "notes/readme.md":
			if !r.Selectable || r.Reason != "" {
				t.Fatal("a file in a subfolder is not offered")
			}
		}
	}
}
