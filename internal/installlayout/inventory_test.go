package installlayout

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func write(t *testing.T, root, rel, body string, mode os.FileMode) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func bundle(t *testing.T) string {
	root := t.TempDir()
	write(t, root, "Dinah.app/Contents/MacOS/dinah-desktop", "window", 0o755)
	write(t, root, "Dinah.app/Contents/MacOS/dinah-mcp-relay", "relay", 0o755)
	write(t, root, "Dinah.app/Contents/Info.plist", "plist", 0o644)
	write(t, root, "dinah", "cli", 0o755)
	return root
}

func take(t *testing.T, root string) Inventory {
	t.Helper()
	inv, err := Take(root)
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func TestIdenticalFoldersHaveNoDifferences(t *testing.T) {
	a, b := bundle(t), bundle(t)
	if d := Compare(take(t, a), take(t, b)); len(d) != 0 {
		t.Fatalf("identical folders differ: %v", d)
	}
}

func TestEveryKindOfChangeIsReported(t *testing.T) {
	root := bundle(t)
	before := take(t, root)
	write(t, root, "Dinah.app/Contents/MacOS/dinah-desktop", "WINDOW", 0o755)
	if err := os.Remove(filepath.Join(root, "dinah")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "extra", "x", 0o644)
	reasons := map[string]string{}
	for _, d := range Compare(before, take(t, root)) {
		reasons[d.Path] = d.Reason
	}
	want := map[string]string{
		"Dinah.app/Contents/MacOS/dinah-desktop": "content changed",
		"dinah":                                  "missing after",
		"extra":                                  "added after",
	}
	for path, reason := range want {
		if reasons[path] != reason {
			t.Fatalf("%s: got %q, want %q (all: %v)", path, reasons[path], reason, reasons)
		}
	}
	if len(reasons) != len(want) {
		t.Fatalf("unexpected differences: %v", reasons)
	}
}

func TestLostExecutableBitIsReportedWhereTheSystemHasBits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission bits to record")
	}
	root := bundle(t)
	before := take(t, root)
	if err := os.Chmod(filepath.Join(root, "Dinah.app/Contents/MacOS/dinah-desktop"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := Compare(before, take(t, root))
	if len(d) != 1 || d[0].Path != "Dinah.app/Contents/MacOS/dinah-desktop" {
		t.Fatalf("expected one permission difference, got %v", d)
	}
}

func TestSymlinksAreRecordedNotFollowed(t *testing.T) {
	root := bundle(t)
	outside := t.TempDir()
	write(t, outside, "secret", "outside", 0o644)
	link := filepath.Join(root, "Dinah.app", "Contents", "outside-link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("this system does not allow symbolic links here:", err)
	}
	inv := take(t, root)
	for _, e := range inv.Entries {
		if e.Path == "Dinah.app/Contents/outside-link" {
			if e.Kind != "symlink" || e.Target == "" {
				t.Fatalf("link recorded as %+v", e)
			}
		}
		if e.Path == "Dinah.app/Contents/outside-link/secret" {
			t.Fatal("the walk followed a link out of the folder")
		}
	}
	// A retargeted link is a difference.
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range Compare(inv, take(t, root)) {
		if d.Path == "Dinah.app/Contents/outside-link" && d.Reason == "link target changed" {
			found = true
		}
	}
	if !found {
		t.Fatal("a retargeted link was not reported")
	}
}

func TestRootMustBeAFolder(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "f")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Take(file); err == nil {
		t.Fatal("a file must not be accepted as an inventory root")
	}
}
