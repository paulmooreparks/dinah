package installlayout

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func journalFor(dst, token string, had bool) string {
	data, _ := json.Marshal(map[string]any{"marker": "dinah-bundle-replacement-v2", "dst": dst, "token": token, "hadPrevious": had})
	return string(data)
}

func TestARecordWithAMalformedTransactionIdentifierRemovesNothing(t *testing.T) {
	for _, token := range []string{"", "short", "../../escape000000", "ZZZZZZZZZZZZZZZZ", "0123456789ABCDEF", "0123456789abcdef0"} {
		a := darwin(t)
		installed, fresh := t.TempDir(), t.TempDir()
		bundleAt(t, installed, "v1")
		bundleAt(t, fresh, "v2")
		dst := filepath.Join(installed, "Dinah.app")
		// Same-directory names that begin with the bundle's name and a dot, and
		// that the old matching rule would have accepted.
		for _, name := range []string{"Dinah.app.installing-" + token, "Dinah.app.replaced-" + token, "Dinah.app.other"} {
			if token == "" || strings.ContainsAny(name, "/\\") {
				continue
			}
			put(t, installed, name+"/keep.txt", "somebody else's", 0o644)
		}
		put(t, installed, "Dinah.app.replacement", journalFor(dst, token, true), 0o600)
		if err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed); err == nil {
			t.Fatalf("token %q must be refused", token)
		}
		for _, name := range []string{"Dinah.app.installing-" + token, "Dinah.app.replaced-" + token, "Dinah.app.other"} {
			if token == "" || strings.ContainsAny(name, "/\\") {
				continue
			}
			if got := readAll(t, filepath.Join(installed, name, "keep.txt")); got != "somebody else's" {
				t.Fatalf("token %q: %s was touched", token, name)
			}
		}
		if got := readAll(t, filepath.Join(dst, "Contents", "MacOS", "dinah")); got != "cli v1" {
			t.Fatalf("token %q: the installed bundle was changed", token)
		}
	}
}

func TestARecordThatIsNotOursOrIsForAnotherBundleIsRefused(t *testing.T) {
	a := darwin(t)
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, installed, "v1")
	bundleAt(t, fresh, "v2")
	dst := filepath.Join(installed, "Dinah.app")
	for _, record := range []string{"not json at all", journalFor(filepath.Join(installed, "Other.app"), "0123456789abcdef", true), `{"marker":"something-else","dst":"x","token":"0123456789abcdef"}`} {
		put(t, installed, "Dinah.app.replacement", record, 0o600)
		put(t, installed, "Dinah.app.installing-0123456789abcdef/keep.txt", "x", 0o644)
		if err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed); err == nil {
			t.Fatalf("record %q must be refused", record)
		}
		if got := readAll(t, filepath.Join(installed, "Dinah.app.installing-0123456789abcdef", "keep.txt")); got != "x" {
			t.Fatal("a path was removed on a record that is not ours")
		}
		if got := readAll(t, filepath.Join(dst, "Contents", "MacOS", "dinah")); got != "cli v1" {
			t.Fatal("the installed bundle was changed")
		}
	}
}

func TestARecordWhoseIdentifierDerivesTheRealNamesIsReconciled(t *testing.T) {
	a := darwin(t)
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, installed, "v1")
	bundleAt(t, fresh, "v2")
	dst := filepath.Join(installed, "Dinah.app")
	token := "0123456789abcdef"
	if err := os.Rename(dst, dst+".replaced-"+token); err != nil {
		t.Fatal(err)
	}
	put(t, installed, "Dinah.app.installing-"+token+"/partial.txt", "x", 0o644)
	put(t, installed, "Dinah.app.replacement", journalFor(dst, token, true), 0o600)
	if err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, filepath.Join(dst, "Contents", "MacOS", "dinah")); got != "cli v2" {
		t.Fatalf("got %q", got)
	}
	assertOnlyBundle(t, installed)
}

func TestAnInterruptedFirstInstallIsCleanedUpAndRetried(t *testing.T) {
	a := darwin(t)
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, fresh, "v1")
	interrupt(t, a, filepath.Join(fresh, "Dinah.app"), installed)
	// The copy is staged, no bundle is in place and nothing is aside.
	entries, _ := os.ReadDir(installed)
	var staged int
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "Dinah.app.installing-") {
			staged++
		}
	}
	if staged != 1 {
		t.Fatalf("the interruption left %d staged copies, want 1", staged)
	}
	if err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed); err != nil {
		t.Fatalf("the retry of an interrupted first installation failed: %v", err)
	}
	if got := readAll(t, filepath.Join(installed, "Dinah.app", "Contents", "MacOS", "dinah")); got != "cli v1" {
		t.Fatalf("got %q", got)
	}
	assertOnlyBundle(t, installed)
}

func TestAMissingPreviousBundleIsReportedAndNotTreatedAsAFirstInstall(t *testing.T) {
	a := darwin(t)
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, fresh, "v2")
	dst := filepath.Join(installed, "Dinah.app")
	token := "0123456789abcdef"
	// A previous bundle was installed when the replacement began, and now there
	// is no bundle and no moved-aside copy. Only a staged copy remains.
	put(t, installed, "Dinah.app.installing-"+token+"/Contents/x", "x", 0o644)
	put(t, installed, "Dinah.app.replacement", journalFor(dst, token, true), 0o600)
	err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed)
	if err == nil || !strings.Contains(err.Error(), "not expected") {
		t.Fatalf("a missing previous bundle must be reported: %v", err)
	}
	if _, e := os.Lstat(filepath.Join(installed, "Dinah.app.installing-"+token)); e != nil {
		t.Fatal("the staged copy was removed although the state was not understood")
	}
	if _, e := os.Lstat(filepath.Join(installed, "Dinah.app.replacement")); e != nil {
		t.Fatal("the record was removed")
	}
}

func TestAFailedCleanupKeepsTheRecordAndALaterRetrySucceeds(t *testing.T) {
	a := darwin(t)
	installed, fresh := t.TempDir(), t.TempDir()
	bundleAt(t, fresh, "v1")
	interrupt(t, a, filepath.Join(fresh, "Dinah.app"), installed)
	a.remove = func(string) error { return errors.New("the copy is in use") }
	err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed)
	if err == nil || !strings.Contains(err.Error(), "record was kept") {
		t.Fatalf("a failed cleanup must be reported and keep the record: %v", err)
	}
	if _, e := os.Lstat(filepath.Join(installed, "Dinah.app.replacement")); e != nil {
		t.Fatal("the record was removed although the cleanup failed")
	}
	a.remove = nil
	if err := a.InstallBundle(filepath.Join(fresh, "Dinah.app"), installed); err != nil {
		t.Fatalf("the retry after the cleanup could succeed failed: %v", err)
	}
	assertOnlyBundle(t, installed)
}

func TestAnErrorOtherThanAbsenceIsNotReadAsAbsence(t *testing.T) {
	if ok, err := present(filepath.Join(t.TempDir(), "missing")); ok || err != nil {
		t.Fatalf("a missing path is absent without an error: %v %v", ok, err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports a path below a file as not found")
	}
	dir := t.TempDir()
	put(t, dir, "file", "x", 0o644)
	if _, err := present(filepath.Join(dir, "file", "child")); err == nil {
		t.Fatal("a path below a regular file cannot be examined and must be an error, not absence")
	}
}
