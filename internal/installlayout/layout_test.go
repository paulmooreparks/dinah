package installlayout

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const plist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Dinah</string>
<key>CFBundleExecutable</key><string>dinah-desktop</string>
</dict></plist>`

func put(t *testing.T, root, rel, body string, mode os.FileMode) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

// installed builds a program folder for the platform with invented content,
// plus an unrelated file the adapter must leave alone.
func installed(t *testing.T, goos, version string) string {
	root := t.TempDir()
	put(t, root, "unrelated.txt", "not ours", 0o644)
	switch goos {
	case "darwin":
		put(t, root, "Dinah.app/Contents/MacOS/dinah-desktop", "window "+version, 0o755)
		put(t, root, "Dinah.app/Contents/MacOS/dinah-mcp-relay", "relay "+version, 0o755)
		put(t, root, "Dinah.app/Contents/Info.plist", plist, 0o644)
		put(t, root, "Dinah.app/Contents/Resources/icon.icns", "icon "+version, 0o644)
		put(t, root, "Dinah.app/Contents/MacOS/dinah", "cli "+version, 0o755)
	default:
		ext := ""
		if goos == "windows" {
			ext = ".exe"
		}
		for _, n := range []string{"dinah", "dinah-desktop", "dinah-mcp-relay"} {
			put(t, root, n+ext, n+" "+version, 0o755)
		}
	}
	return root
}

func platforms() []string { return []string{"windows", "linux", "darwin"} }

func TestRecoveryRestoresThePreviousProgramsExactly(t *testing.T) {
	for _, goos := range platforms() {
		t.Run(goos, func(t *testing.T) {
			a, err := testAdapter(goos)
			if err != nil {
				t.Fatal(err)
			}
			programs := installed(t, goos, "v1")
			backup := filepath.Join(t.TempDir(), "backup")
			before, err := a.Snapshot(programs, backup)
			if err != nil {
				t.Fatal(err)
			}
			// An installation replaces every program and adds a file of its own.
			for _, item := range a.ProgramSet() {
				path := filepath.Join(programs, filepath.FromSlash(item.InstallPath))
				if err := os.RemoveAll(path); err != nil {
					t.Fatal(err)
				}
			}
			fresh := installed(t, goos, "v2")
			for _, item := range a.ProgramSet() {
				if err := copyTree(filepath.Join(fresh, filepath.FromSlash(item.InstallPath)), filepath.Join(programs, filepath.FromSlash(item.InstallPath))); err != nil {
					t.Fatal(err)
				}
			}
			bad, err := a.Verify(programs, backup)
			if err != nil || bad.Passed {
				t.Fatalf("a replaced program set must not verify as the backup: %+v %v", bad, err)
			}
			if err := a.Restore(backup, programs); err != nil {
				t.Fatal(err)
			}
			good, err := a.Verify(programs, backup)
			if err != nil || !good.Passed || good.InstalledDigest != before.Digest() {
				t.Fatalf("restored programs must verify as the backup: %+v %v", good, err)
			}
			if b, _ := os.ReadFile(filepath.Join(programs, "unrelated.txt")); string(b) != "not ours" {
				t.Fatal("an unrelated file was touched")
			}
			if _, err := a.LaunchPaths(programs); err != nil {
				t.Fatalf("launch paths after recovery: %v", err)
			}
		})
	}
}

func TestRestoringTheBackupOfAFirstInstallationRemovesWhatItAdded(t *testing.T) {
	a, _ := testAdapter("linux")
	programs := t.TempDir()
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := a.Snapshot(programs, backup); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"dinah", "dinah-desktop", "dinah-mcp-relay"} {
		put(t, programs, n, "new", 0o755)
	}
	put(t, programs, "other.txt", "keep", 0o644)
	if err := a.Restore(backup, programs); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"dinah", "dinah-desktop", "dinah-mcp-relay"} {
		if _, err := os.Lstat(filepath.Join(programs, n)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s survived the restore of a first installation", n)
		}
	}
	if _, err := os.Stat(filepath.Join(programs, "other.txt")); err != nil {
		t.Fatal("an unrelated file was removed")
	}
}

func TestADamagedBackupIsRefusedBeforeAnythingIsTouched(t *testing.T) {
	for _, damage := range []string{"content", "missing", "record"} {
		t.Run(damage, func(t *testing.T) {
			a, _ := testAdapter("darwin")
			programs := installed(t, "darwin", "v1")
			backup := filepath.Join(t.TempDir(), "backup")
			if _, err := a.Snapshot(programs, backup); err != nil {
				t.Fatal(err)
			}
			switch damage {
			case "content":
				put(t, backup, "Dinah.app/Contents/MacOS/dinah-desktop", "tampered", 0o755)
			case "missing":
				if err := os.Remove(filepath.Join(backup, "Dinah.app", "Contents", "MacOS", "dinah-mcp-relay")); err != nil {
					t.Fatal(err)
				}
			case "record":
				put(t, backup, snapshotFile, "{}", 0o600)
			}
			// The installed programs change after the backup, so a wrong restore would show.
			put(t, programs, "Dinah.app/Contents/MacOS/dinah", "cli changed after backup", 0o755)
			err := a.Restore(backup, programs)
			if !errors.Is(err, ErrBackupDamaged) {
				t.Fatalf("a damaged backup must be refused, got %v", err)
			}
			if b, _ := os.ReadFile(filepath.Join(programs, "Dinah.app", "Contents", "MacOS", "dinah")); string(b) != "cli changed after backup" {
				t.Fatal("the installed programs were touched by a refused restore")
			}
			if err := a.CheckSnapshot(backup); !errors.Is(err, ErrBackupDamaged) {
				t.Fatalf("CheckSnapshot must report the damage: %v", err)
			}
		})
	}
}

func TestSnapshotRefusesANonEmptyFolder(t *testing.T) {
	a, _ := testAdapter("linux")
	dest := t.TempDir()
	put(t, dest, "x", "x", 0o644)
	if _, err := a.Snapshot(installed(t, "linux", "v1"), dest); err == nil {
		t.Fatal("a backup folder that already holds files must be refused")
	}
}

func TestLaunchPathsNameTheBundleExecutableFromItsPropertyList(t *testing.T) {
	a, _ := testAdapter("darwin")
	programs := installed(t, "darwin", "v1")
	paths, err := a.LaunchPaths(programs)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(programs, "Dinah.app", "Contents", "MacOS", "dinah-desktop")
	found := false
	for _, p := range paths {
		if p == want {
			found = true
		}
	}
	if !found || len(paths) != 3 {
		t.Fatalf("launch paths %v do not include %s", paths, want)
	}
	// A property list naming another executable changes the launch path.
	put(t, programs, "Dinah.app/Contents/Info.plist", strings.Replace(plist, "dinah-desktop", "renamed", 1), 0o644)
	if _, err := a.LaunchPaths(programs); err == nil {
		t.Fatal("a property list that names a missing executable must be an error")
	}
	put(t, programs, "Dinah.app/Contents/Info.plist", "bplist00 not xml", 0o644)
	if _, err := a.LaunchPaths(programs); err == nil {
		t.Fatal("a property list that is not XML must be an error, not a guess")
	}
}

func TestLaunchPathsRequireExecuteBitsWhereTheSystemHasThem(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no execute bits")
	}
	a, _ := testAdapter("linux")
	programs := installed(t, "linux", "v1")
	if err := os.Chmod(filepath.Join(programs, "dinah-desktop"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.LaunchPaths(programs); err == nil {
		t.Fatal("a program without execute permission must not be a launch path")
	}
}

func TestUnknownPlatformIsRefused(t *testing.T) {
	if _, err := testAdapter("plan9"); err == nil {
		t.Fatal("a platform with no layout must be refused")
	}
}

// testAdapter is ForPlatform without the signature check. These tests build
// invented bundles, which cannot carry a real signature, so on a Mac they
// would fail the check for the wrong reason. The real signature is proved on
// the real bundle by the macOS layout job and by cmd layoutcheck.
func testAdapter(goos string) (*Adapter, error) {
	a, err := ForPlatform(goos)
	if a != nil {
		a.signature = nil
		a.exclusion = testExclusion{}
	}
	return a, err
}

// testExclusion stands in for the transaction's proof of exclusive access. The
// tests run on a folder nothing else uses, so it is true, and it proves
// nothing about a real installation.
type testExclusion struct{}

func (testExclusion) Held() error { return nil }

// needsStandalonePrograms skips a test that is about the standalone programs of
// a program folder. The macOS layout is one application bundle with the command
// line and the relay inside it, so it has none. Whether the installer moves
// programs out of an earlier home folder bin on a Mac is not decided, and until
// it is the adapter does not capture that folder there.
func needsStandalonePrograms(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "darwin" {
		t.Skip("the macOS layout has no standalone programs in a program folder")
	}
}
