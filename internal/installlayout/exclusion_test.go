package installlayout

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"studio/internal/profile"
	"studio/internal/programs"
)

type withdrawn struct{ err error }

func (w withdrawn) Held() error { return w.err }

func programCountOf(a *Adapter) int {
	n := 0
	for _, item := range a.ProgramSet() {
		if item.Kind == KindProgram {
			n++
		}
	}
	return n
}

func TestNothingIsCopiedOrChangedWithoutProofOfExclusiveAccess(t *testing.T) {
	a, err := ForPlatform("linux") // no exclusion supplied
	if err != nil {
		t.Fatal(err)
	}
	programsDir := release(t, a, "v1")
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := a.Snapshot(programsDir, backup); !errors.Is(err, ErrExclusionRequired) {
		t.Fatalf("a snapshot without exclusion must be refused: %v", err)
	}
	if _, err := os.Stat(backup); err == nil {
		t.Fatal("a refused snapshot must not create the backup folder")
	}
	if err := a.HoldRecoveryCopies(programsDir, "g"); !errors.Is(err, ErrExclusionRequired) {
		t.Fatalf("a hold without exclusion must be refused: %v", err)
	}
	if _, err := os.Stat(filepath.Join(programsDir, ".recovery-pins.json")); err == nil {
		t.Fatal("a refused hold must not write the pin file")
	}
	// Exclusion that was held and is then lost refuses the next operation, with its reason.
	lost := withdrawn{errors.New("a process opened the store")}
	b, _ := ForPlatform("linux", WithExclusion(lost))
	if _, err := b.Snapshot(programsDir, filepath.Join(t.TempDir(), "b2")); !errors.Is(err, ErrExclusionRequired) || !strings.Contains(err.Error(), "a process opened the store") {
		t.Fatalf("lost exclusion must be refused with its reason: %v", err)
	}
	// A restore is refused too, even with a valid backup.
	good, _ := testAdapter("linux")
	valid := filepath.Join(t.TempDir(), "valid")
	if _, err := good.Snapshot(programsDir, valid); err != nil {
		t.Fatal(err)
	}
	window := profile.Current().WindowProgram
	put(t, programsDir, window, "changed", 0o755)
	if err := a.Restore(valid, programsDir); !errors.Is(err, ErrExclusionRequired) {
		t.Fatalf("a restore without exclusion must be refused: %v", err)
	}
	if readAll(t, filepath.Join(programsDir, window)) != "changed" {
		t.Fatal("a refused restore changed the programs")
	}
	// Reading and verifying need no exclusion.
	if err := a.CheckSnapshot(valid); err != nil {
		t.Fatalf("checking a backup is read-only and needs no exclusion: %v", err)
	}
	if _, err := a.Verify(programsDir, valid); err != nil {
		t.Fatalf("verifying is read-only and needs no exclusion: %v", err)
	}
	if err := WithExclusion(nil)(a); err == nil {
		t.Fatal("a nil exclusion must be refused")
	}
}

func TestIdenticalBytesInTwoGenerationsAreRetainedButProveNoMembership(t *testing.T) {
	a, _, _, _ := layoutWithEditor(t)
	programsDir := release(t, a, "same")
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := a.Snapshot(programsDir, backup); err != nil {
		t.Fatal(err)
	}
	// Two installations in a row each place bytes identical to what was there, so
	// each sets aside a copy with the same bytes as the backup. Nothing records
	// which installation made which copy.
	same := release(t, a, "same")
	install(t, a, same, programsDir)
	install(t, a, same, programsDir)
	trace, err := a.TraceRecoveryCopies(programsDir, backup)
	if err != nil {
		t.Fatal(err)
	}
	if want := 2 * programCountOf(a); len(trace.Copies) != want {
		t.Fatalf("both generations' identical copies match and are both retained: got %d, want %d", len(trace.Copies), want)
	}
	// Removing one matching copy loses nothing a recovery needs: the verified
	// backup is the authority and restores independently of every copy.
	if err := os.Remove(filepath.Join(programsDir, trace.Copies[0])); err != nil {
		t.Fatal(err)
	}
	put(t, programsDir, profile.Current().WindowProgram, "damaged", 0o755)
	if err := a.Restore(backup, programsDir); err != nil {
		t.Fatal(err)
	}
	if rep, err := a.Verify(programsDir, backup); err != nil || !rep.Passed {
		t.Fatalf("the backup must restore without any copy: %+v %v", rep, err)
	}
}

func TestRetentionPlacedBeforeTheReplacementSurvivesAnInterruptionBeforePinning(t *testing.T) {
	a, editor, _, _ := layoutWithEditor(t)
	programsDir := release(t, a, "v1")
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := a.Snapshot(programsDir, backup); err != nil {
		t.Fatal(err)
	}
	if err := a.HoldRecoveryCopies(programsDir, "gen"); err != nil {
		t.Fatal(err)
	}
	// The replacement makes set-aside copies, then the installer stops before it
	// pins them. Sweeps run, as the window's sweep at start would.
	install(t, a, release(t, a, "v2"), programsDir)
	install(t, a, release(t, a, "v3"), programsDir)
	service := programs.NewSetAsideService(programsDir, append(programNamesOf(a), editor))
	for i := 0; i < 2; i++ {
		if _, err := service.Sweep(); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(programsDir)
	var asides int
	for _, e := range entries {
		if strings.Contains(e.Name(), ".old-") {
			asides++
		}
	}
	if want := 2 * programCountOf(a); asides != want {
		t.Fatalf("every copy made during the interrupted installation must be retained: found %d, want %d", asides, want)
	}
	// The transaction resumes: it pins the exact copies and releases the hold.
	if _, err := a.PinRecoveryCopies(programsDir, backup, "gen"); err != nil {
		t.Fatal(err)
	}
	if err := programs.ReleaseHold(programsDir, "gen"); err != nil {
		t.Fatal(err)
	}
	if err := programs.UnpinSetAside(programsDir, "gen"); err != nil {
		t.Fatal(err)
	}
}

func TestARestoreInterruptedAtAnyItemFinishesWhenRunAgain(t *testing.T) {
	// setup lays out a release, takes the backup and then installs another
	// release over it with a launchable the installation adds.
	setup := func(t *testing.T) (a *Adapter, programsDir, backup, shortcut, added string) {
		a, _, shortcut, added = layoutWithEditor(t)
		programsDir = release(t, a, "v1")
		if err := os.WriteFile(shortcut, []byte("shortcut v1"), 0o644); err != nil {
			t.Fatal(err)
		}
		backup = filepath.Join(t.TempDir(), "backup")
		if _, err := a.Snapshot(programsDir, backup); err != nil {
			t.Fatal(err)
		}
		install(t, a, release(t, a, "v2"), programsDir)
		if err := os.WriteFile(shortcut, []byte("shortcut v2"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(added, []byte("added"), 0o644); err != nil {
			t.Fatal(err)
		}
		return a, programsDir, backup, shortcut, added
	}
	// The number of copies a restore makes depends on the layout, so it is
	// counted on a first, uninterrupted restore and not assumed.
	copies := 0
	{
		a, programsDir, backup, _, _ := setup(t)
		real := a.copyTree
		a.copyTree = func(src, dst string) error { copies++; return real(src, dst) }
		if err := a.Restore(backup, programsDir); err != nil {
			t.Fatal(err)
		}
	}
	if copies == 0 {
		t.Fatal("a restore of this layout made no copies, so there is nothing to interrupt")
	}
	for k := 1; k <= copies; k++ {
		k := k
		t.Run("failing copy number "+strconv.Itoa(k), func(t *testing.T) {
			a, programsDir, backup, _, added := setup(t)
			real := a.copyTree
			calls := 0
			a.copyTree = func(src, dst string) error {
				calls++
				if calls == k {
					return errors.New("the disk was removed")
				}
				return real(src, dst)
			}
			if err := a.Restore(backup, programsDir); err == nil {
				t.Fatal("the injected failure did not stop the restore")
			}
			// After the interruption every program is whole: the previous or the
			// new version, never missing or half written.
			for _, item := range a.ProgramSet() {
				if item.Kind != KindProgram {
					continue
				}
				got := readAll(t, filepath.Join(programsDir, item.InstallPath))
				if got != item.Name+" v1" && got != item.Name+" v2" {
					t.Fatalf("%s is neither version after an interrupted restore: %q", item.Name, got)
				}
			}
			a.copyTree = real
			if err := a.Restore(backup, programsDir); err != nil {
				t.Fatal(err)
			}
			if rep, err := a.Verify(programsDir, backup); err != nil || !rep.Passed {
				t.Fatalf("a restore run again after an interruption must finish: %+v %v", rep, err)
			}
			if _, err := os.Lstat(added); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("the launchable the installation added survived the finished restore")
			}
		})
	}
}
