package hostintegration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, dir, rel string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

func TestAFolderScopeRollsBackShortcutsAndKeepsLaterAndUnrelatedFiles(t *testing.T) {
	menu := filepath.Join(t.TempDir(), "Programs")
	writeFile(t, menu, "Mine.lnk", "points at the old program")
	writeFile(t, menu, "Unrelated.lnk", "unrelated")
	writeFile(t, menu, "Sub/Deep.lnk", "in a subfolder")
	h := NewHost()
	if err := h.AddFolder("menu", menu); err != nil {
		t.Fatal(err)
	}
	s0, err := h.Capture()
	if err != nil {
		t.Fatal(err)
	}
	// The installation adds a shortcut and retargets the person's.
	writeFile(t, menu, "Product.lnk", "new shortcut")
	writeFile(t, menu, "Mine.lnk", "points at the new program")
	s1, err := h.Capture()
	if err != nil {
		t.Fatal(err)
	}
	changes := Diff(s0, s1)
	if len(changes) != 2 {
		t.Fatalf("expected an add and a modify, got %v", changes)
	}
	writeFile(t, menu, "Later.lnk", "added after the installation")
	actions, err := Rollback(changes, h, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := readFile(t, menu, "Mine.lnk"); got != "points at the old program" {
		t.Fatalf("the person's shortcut was not put back: %q", got)
	}
	if _, ok := readFile(t, menu, "Product.lnk"); ok {
		t.Fatal("the shortcut the installation added is still there")
	}
	for _, keep := range []string{"Unrelated.lnk", "Later.lnk", "Sub/Deep.lnk"} {
		if _, ok := readFile(t, menu, keep); !ok {
			t.Fatalf("%s was lost", keep)
		}
	}
	for _, a := range actions {
		if a.Outcome != Restored && a.Outcome != Removed {
			t.Fatalf("unexpected outcome %+v", a)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(menu, ".hostintegration-*")); len(left) != 0 {
		t.Fatalf("a temporary file was left behind: %v", left)
	}
}

func TestAFolderThatDoesNotExistYetHasNoFilesAndIsCreatedOnRestore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "applications")
	h := NewHost()
	if err := h.AddFolder("apps", dir); err != nil {
		t.Fatal(err)
	}
	s0, err := h.Capture()
	if err != nil || len(s0) != 0 {
		t.Fatalf("a missing folder has no entries: %v %v", s0, err)
	}
	writeFile(t, dir, "editor.desktop", "entry")
	s1, _ := h.Capture()
	if _, err := Rollback(Diff(s0, s1), h, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := readFile(t, dir, "editor.desktop"); ok {
		t.Fatal("the entry the installation added is still there")
	}
	// A removal by the installation is undone even though the folder is gone.
	writeFile(t, dir, "old.desktop", "was here")
	before, _ := h.Capture()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	after, _ := h.Capture()
	if _, err := Rollback(Diff(before, after), h, nil); err != nil {
		t.Fatal(err)
	}
	if got, ok := readFile(t, dir, "old.desktop"); !ok || got != "was here" {
		t.Fatal("a removed file and its folder were not recreated")
	}
}

func TestAScopeRefusesWhatItWasNotGiven(t *testing.T) {
	h := NewHost()
	if err := h.AddFolder("a", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := h.AddFolder("a", t.TempDir()); err == nil {
		t.Fatal("a scope name may be used once")
	}
	if err := h.AddFolder("b|c", t.TempDir()); err == nil {
		t.Fatal("a scope name with the separator must be refused")
	}
	if err := h.AddFolder("rel", "relative/path"); err == nil {
		t.Fatal("a relative folder must be refused")
	}
	if _, _, err := h.Get(ID{Scope: "unwatched", Kind: KindFile, Path: "x"}); err == nil {
		t.Fatal("an unwatched scope must be refused")
	}
	if err := h.Put(Entry{ID: ID{Scope: "a", Kind: KindFile, Path: "../escape"}, Data: []byte("x")}); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("a path that leaves the watched folder must be refused: %v", err)
	}
	if err := h.Put(Entry{ID: ID{Scope: "a", Kind: KindValue, Path: "x", Name: "y"}}); err == nil {
		t.Fatal("a folder scope holds files only")
	}
}

func TestAFileLargerThanTheLimitIsAnErrorNotACopy(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big"), make([]byte, maxFileBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	h := NewHost()
	if err := h.AddFolder("a", dir); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Capture(); err == nil {
		t.Fatal("a watched folder holding a large file must fail loudly")
	}
}
