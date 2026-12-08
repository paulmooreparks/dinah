package installlayout

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const bundlePlist = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.example.product</string>
<key>CFBundleExecutable</key><string>dinah-desktop</string>
</dict></plist>`

func darwin(t *testing.T) *Adapter {
	a, err := testAdapter("darwin")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func bundleAt(t *testing.T, root, version string) {
	put(t, root, "Dinah.app/Contents/MacOS/dinah-desktop", "window "+version, 0o755)
	put(t, root, "Dinah.app/Contents/MacOS/dinah-mcp-relay", "relay "+version, 0o755)
	put(t, root, "Dinah.app/Contents/MacOS/dinah", "cli "+version, 0o755)
	put(t, root, "Dinah.app/Contents/Info.plist", bundlePlist, 0o644)
}

func TestTheMacLayoutIsTheBundleAloneWithTheCommandLineInsideIt(t *testing.T) {
	a := darwin(t)
	items := a.ProgramSet()
	if len(items) != 1 || items[0].Kind != KindBundle {
		t.Fatalf("the macOS layout is one bundle, got %+v", items)
	}
	root := t.TempDir()
	bundleAt(t, root, "v1")
	paths, err := a.LaunchPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	var cli bool
	for _, p := range paths {
		if filepath.Base(p) == "dinah" && strings.Contains(filepath.ToSlash(p), "Dinah.app/Contents/MacOS/") {
			cli = true
		}
	}
	if !cli || len(paths) != 3 {
		t.Fatalf("the window, the relay and the command line inside the bundle must be launch paths: %v", paths)
	}
}

func TestInstallBundleReplacesTheWholeBundleAndLeavesNothingOfTheOld(t *testing.T) {
	a := darwin(t)
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, installed, "v1")
	put(t, installed, "Dinah.app/Contents/Resources/only-in-old.txt", "old", 0o644)
	bundleAt(t, fresh, "v2")
	if err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, filepath.Join(installed, "Dinah.app", "Contents", "MacOS", "dinah")); got != "cli v2" {
		t.Fatalf("the command line inside the bundle is %q", got)
	}
	if _, err := os.Lstat(filepath.Join(installed, "Dinah.app", "Contents", "Resources", "only-in-old.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a file of the old bundle survived, so the replacement was not one unit")
	}
	assertOnlyBundle(t, installed)
}

func TestInstallBundleRefusesANewBundleThatFailsItsSignatureAndChangesNothing(t *testing.T) {
	a := darwin(t)
	a.signature = func(path string) error { return errors.New("the signature does not match the contents") }
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, installed, "v1")
	bundleAt(t, fresh, "v2")
	err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed)
	if err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("a bundle that fails its signature must be refused: %v", err)
	}
	if got := readAll(t, filepath.Join(installed, "Dinah.app", "Contents", "MacOS", "dinah")); got != "cli v1" {
		t.Fatal("the installed bundle was changed by a refused replacement")
	}
	assertOnlyBundle(t, installed)
}

func TestInstallBundleInstallsOverNothingAndNeedsExclusion(t *testing.T) {
	a := darwin(t)
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, fresh, "v1")
	if err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed); err != nil {
		t.Fatalf("a first installation has no bundle to replace: %v", err)
	}
	b, err := ForPlatform("darwin") // no exclusion
	if err != nil {
		t.Fatal(err)
	}
	if err := b.InstallBundle(filepath.Join(fresh, "Dinah.app"), t.TempDir()); !errors.Is(err, ErrExclusionRequired) {
		t.Fatalf("a replacement without exclusion must be refused: %v", err)
	}
	win, _ := testAdapter("linux")
	if err := win.InstallBundle(filepath.Join(fresh, "Dinah.app"), t.TempDir()); err == nil {
		t.Fatal("a layout with no bundle must refuse to replace one")
	}
}

func TestARecoveryOfTheBundleRestoresItWholeFromTheApplicationSupportFolder(t *testing.T) {
	a := darwin(t)
	home := t.TempDir()
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, installed, "v1")
	bundleAt(t, fresh, "v2")
	folder, err := BundleRecoveryFolder(filepath.Join(installed, "Dinah.app"), home, "com.example.product")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "Library", "Application Support", "com.example.product", "recovery")
	if folder != want {
		t.Fatalf("the recovery folder is %s, want %s", folder, want)
	}
	backup := filepath.Join(folder, "generation-1")
	before, err := a.Snapshot(installed, backup)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed); err != nil {
		t.Fatal(err)
	}
	if rep, err := a.Verify(installed, backup); err != nil || rep.Passed {
		t.Fatalf("the replaced bundle must not verify as the backup: %+v %v", rep, err)
	}
	if err := a.Restore(backup, installed); err != nil {
		t.Fatal(err)
	}
	rep, err := a.Verify(installed, backup)
	if err != nil || !rep.Passed || rep.InstalledDigest != before.Digest() {
		t.Fatalf("the restored bundle must be the previous one: %+v %v", rep, err)
	}
	if got := readAll(t, filepath.Join(installed, "Dinah.app", "Contents", "MacOS", "dinah")); got != "cli v1" {
		t.Fatalf("the command line inside the restored bundle is %q", got)
	}
	// Nothing of the recovery was put inside the bundle.
	entries, _ := os.ReadDir(installed)
	for _, e := range entries {
		if e.Name() != "Dinah.app" {
			t.Fatalf("an unexpected entry beside the bundle: %s", e.Name())
		}
	}
}

func TestBundleRecoveryFolderRefusesWhatCannotNameAFolder(t *testing.T) {
	home := t.TempDir()
	if _, err := BundleRecoveryFolder(filepath.Join(t.TempDir(), "Missing.app"), home, "com.example.product"); err == nil {
		t.Fatal("a bundle with no property list must be refused")
	}
	root := t.TempDir()
	put(t, root, "Dinah.app/Contents/Info.plist", strings.Replace(bundlePlist, "com.example.product", "../escape", 1), 0o644)
	if _, err := BundleRecoveryFolder(filepath.Join(root, "Dinah.app"), home, "com.example.product"); err == nil {
		t.Fatal("an identifier that is not a plain name must be refused")
	}
	put(t, root, "Dinah.app/Contents/Info.plist", "bplist00 not xml", 0o644)
	if _, err := BundleRecoveryFolder(filepath.Join(root, "Dinah.app"), home, "com.example.product"); err == nil {
		t.Fatal("a binary property list must be refused, not guessed")
	}
	if _, err := BundleRecoveryFolder(filepath.Join(root, "Dinah.app"), "relative/home", "com.example.product"); err == nil {
		t.Fatal("a relative home must be refused")
	}
}

func TestTheInstalledCommandLinePathIsShownWithoutChangingShellSettings(t *testing.T) {
	a := darwin(t)
	root := t.TempDir()
	bundleAt(t, root, "v1")
	path, err := a.InstalledCLIPath(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "Dinah.app", "Contents", "MacOS", "dinah"); path != want {
		t.Fatalf("the command line path is %s, want %s", path, want)
	}
	note := CLINote(path)
	for _, must := range []string{path, filepath.Dir(path), "does not change your shell settings"} {
		if !strings.Contains(note, must) {
			t.Fatalf("the note %q lacks %q", note, must)
		}
	}
	linux, _ := testAdapter("linux")
	if _, err := linux.InstalledCLIPath(root); err == nil {
		t.Fatal("a layout with no bundle has no command line inside one")
	}
}
