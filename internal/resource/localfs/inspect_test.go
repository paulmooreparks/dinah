package localfs

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"studio/internal/resource"
)

func TestInspectionDistinguishesMissingParentsFromUnavailableRoot(t *testing.T) {
	root := t.TempDir()
	f := Folder{Root: root}
	missing, err := f.Inspect(context.Background(), "new/notes.txt")
	if err != nil || !missing.Missing {
		t.Fatalf("absent parent: %+v %v", missing, err)
	}
	if _, err = (Folder{Root: filepath.Join(root, "absent")}).Inspect(context.Background(), "notes.txt"); err == nil {
		t.Fatal("unavailable root became an absent file")
	}
	if _, err = f.Inspect(context.Background(), ".private/notes.txt"); err == nil {
		t.Fatal("hidden path treated as an eligible missing file")
	}
}

func TestInspectionBindsTextRevisionAndPreservesBinaryClassification(t *testing.T) {
	root := t.TempDir()
	f := Folder{Root: root}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := f.Inspect(context.Background(), "notes.txt")
	if err != nil || !first.Text || first.Revision != resource.ContentRevision("first") {
		t.Fatalf("text: %+v %v", first, err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte{'a', 0, 'b'}, 0600); err != nil {
		t.Fatal(err)
	}
	changed, err := f.Inspect(context.Background(), "notes.txt")
	if err != nil || changed.Text || changed.Revision == first.Revision {
		t.Fatalf("binary: %+v %v", changed, err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = f.Inspect(cancelled, "notes.txt"); err == nil {
		t.Fatal("cancelled inspection completed")
	}
}
