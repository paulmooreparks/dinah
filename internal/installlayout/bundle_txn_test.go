package installlayout

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func assertOnlyBundle(t *testing.T, dir string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != "Dinah.app" {
			t.Fatalf("an unexpected entry beside the bundle: %s", e.Name())
		}
	}
}

func TestRecoveryFolderRefusesAnIdentifierThatIsNotTheProducts(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	bundleAt(t, root, "v1")
	if _, err := BundleRecoveryFolder(filepath.Join(root, "Dinah.app"), home, "com.example.other"); err == nil {
		t.Fatal("a bundle with another identifier must not name the recovery folder")
	}
	if _, err := BundleRecoveryFolder(filepath.Join(root, "Dinah.app"), home, ""); err == nil {
		t.Fatal("an empty expected identifier must be refused")
	}
}

func TestRecoveryFolderMustStayInsideApplicationSupport(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating links needs a privilege on Windows")
	}
	root, home, outside := t.TempDir(), t.TempDir(), t.TempDir()
	bundleAt(t, root, "v1")
	support := filepath.Join(home, "Library", "Application Support")
	if err := os.MkdirAll(support, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(support, "com.example.product")); err != nil {
		t.Fatal(err)
	}
	if _, err := BundleRecoveryFolder(filepath.Join(root, "Dinah.app"), home, "com.example.product"); err == nil {
		t.Fatal("a link that moves the recovery folder out of Application Support must be refused")
	}
}

// interrupt makes InstallBundle stop between its two renames the way a killed
// process would, by panicking, and recovers so the test can look at what is left.
func interrupt(t *testing.T, a *Adapter, src, dir string) {
	t.Helper()
	a.betweenRenames = func(string, string) { panic("stopped between the renames") }
	defer func() {
		a.betweenRenames = nil
		if recover() == nil {
			t.Fatal("the interruption did not happen")
		}
	}()
	_ = a.InstallBundle(src, dir)
}

func TestARetryAfterAnInterruptionBetweenTheRenamesRestoresThenReplaces(t *testing.T) {
	a := darwin(t)
	installed, fresh, fresh2 := t.TempDir(), t.TempDir(), t.TempDir()
	bundleAt(t, installed, "v1")
	bundleAt(t, fresh, "v2")
	bundleAt(t, fresh2, "v3")
	interrupt(t, a, filepath.Join(fresh, "Dinah.app"), installed)
	if _, err := os.Lstat(filepath.Join(installed, "Dinah.app")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the interruption left a bundle in place, so it did not stop between the renames")
	}
	if err := a.InstallBundle(filepath.Join(fresh2, "Dinah.app"), installed); err != nil {
		t.Fatalf("the retry failed: %v", err)
	}
	if got := readAll(t, filepath.Join(installed, "Dinah.app", "Contents", "MacOS", "dinah")); got != "cli v3" {
		t.Fatalf("the retry installed %q", got)
	}
	assertOnlyBundle(t, installed)
}

func TestARetryAfterAnInterruptionRestoresThePreviousBundleEvenWhenTheRetryFails(t *testing.T) {
	a := darwin(t)
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, installed, "v1")
	bundleAt(t, fresh, "v2")
	interrupt(t, a, filepath.Join(fresh, "Dinah.app"), installed)
	missing := filepath.Join(t.TempDir(), "Missing.app")
	if err := a.InstallBundle(missing, installed); err == nil {
		t.Fatal("a missing source must fail")
	}
	if got := readAll(t, filepath.Join(installed, "Dinah.app", "Contents", "MacOS", "dinah")); got != "cli v1" {
		t.Fatalf("the previous bundle was not restored by the retry: %q", got)
	}
	assertOnlyBundle(t, installed)
}

func TestInstallBundleLeavesUnrelatedSiblingsAlone(t *testing.T) {
	a := darwin(t)
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, installed, "v1")
	bundleAt(t, fresh, "v2")
	names := []string{"Dinah.app.installing", "Dinah.app.replaced", "Dinah.app.replaced-0000"}
	for _, name := range names {
		put(t, installed, name+"/keep.txt", "somebody else's", 0o644)
	}
	if err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if got := readAll(t, filepath.Join(installed, name, "keep.txt")); got != "somebody else's" {
			t.Fatalf("%s was touched", name)
		}
	}
}

func TestAFailedRollbackRenameIsReportedAndTheCopiesAreKept(t *testing.T) {
	a := darwin(t)
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, installed, "v1")
	bundleAt(t, fresh, "v2")
	a.betweenRenames = func(staged, dst string) {
		// The new copy vanishes and something occupies the bundle's place, so
		// both the install rename and the rename back fail.
		os.RemoveAll(staged)
		put(t, filepath.Dir(dst), filepath.Base(dst)+"/occupied.txt", "x", 0o644)
	}
	err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed)
	if err == nil || !strings.Contains(err.Error(), "could not be moved back") {
		t.Fatalf("a failed rollback must be reported with where the previous bundle is: %v", err)
	}
	var kept bool
	entries, _ := os.ReadDir(installed)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "Dinah.app.replaced-") {
			kept = true
			if got := readAll(t, filepath.Join(installed, e.Name(), "Contents", "MacOS", "dinah")); got != "cli v1" {
				t.Fatal("the kept previous bundle is not the previous bundle")
			}
		}
	}
	if !kept {
		t.Fatal("the previous bundle was not kept after the rollback failed")
	}
	if _, err := os.Lstat(filepath.Join(installed, "Dinah.app.replacement")); err != nil {
		t.Fatal("the replacement record was not kept")
	}
}

func TestTheInstalledCommandLineMustBeExecutableWhereTheSystemHasExecuteBits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no execute bits")
	}
	a := darwin(t)
	root := t.TempDir()
	bundleAt(t, root, "v1")
	if err := os.Chmod(filepath.Join(root, "Dinah.app", "Contents", "MacOS", "dinah"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.InstalledCLIPath(root); err == nil {
		t.Fatal("a command line without execute permission must be refused")
	}
}
