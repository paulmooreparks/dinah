package installlayout

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"studio/internal/profile"
	"studio/internal/programs"
)

// legacyBin makes an earlier layout's bin: the programs, one set-aside copy of
// the window program from an earlier update, a notices file the installation
// also moves, and a file that is nobody's business.
func legacyBin(t *testing.T) string {
	bin := t.TempDir()
	p := profile.Current()
	put(t, bin, programs.FileName(p.CommandProgram), "legacy command line", 0o755)
	put(t, bin, programs.FileName(p.WindowProgram), "legacy window", 0o755)
	put(t, bin, programs.FileName(p.WindowProgram)+".old-20261001120000000", "an earlier window", 0o755)
	put(t, bin, "THIRD-PARTY-NOTICES.md", "notices", 0o644)
	put(t, bin, "unrelated.txt", "not an installed file", 0o644)
	return bin
}

func covered(t *testing.T, bin string) *Adapter {
	a, err := ForPlatform(runtime.GOOS, WithExclusion(testExclusion{}), WithLegacyFolder(bin, "THIRD-PARTY-NOTICES.md"))
	if err != nil {
		t.Fatal(err)
	}
	a.signature = nil
	return a
}

func TestAnInstallationOverAnEarlierLayoutIsRecoveredOnBothSides(t *testing.T) {
	needsStandalonePrograms(t)
	bin := legacyBin(t)
	a := covered(t, bin)
	programsDir := t.TempDir()
	backup := filepath.Join(t.TempDir(), "backup")
	before, err := a.Snapshot(programsDir, backup)
	if err != nil {
		t.Fatal(err)
	}
	// The real move: programs and their copies go from the legacy bin to the program folder.
	names := []string{profile.Current().CommandProgram, profile.Current().WindowProgram}
	moved, _, err := programs.MoveOut(bin, programsDir, names, []string{"THIRD-PARTY-NOTICES.md"})
	if err != nil || len(moved) == 0 {
		t.Fatalf("the move did not happen: %v %v", moved, err)
	}
	for _, name := range []string{programs.FileName(profile.Current().WindowProgram), "THIRD-PARTY-NOTICES.md"} {
		if _, err := os.Lstat(filepath.Join(bin, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s should have left the legacy bin", name)
		}
	}
	if rep, err := a.Verify(programsDir, backup); err != nil || rep.Passed {
		t.Fatalf("a moved layout must not verify as the backup: %+v %v", rep, err)
	}
	if err := a.Restore(backup, programsDir); err != nil {
		t.Fatal(err)
	}
	rep, err := a.Verify(programsDir, backup)
	if err != nil || !rep.Passed || rep.InstalledDigest != before.Digest() {
		t.Fatalf("both sides must be as they were: %+v %v", rep, err)
	}
	// The legacy bin has its programs, its set-aside copy and the notices back, and
	// its unrelated file was never touched.
	for name, want := range map[string]string{
		programs.FileName(profile.Current().WindowProgram):                            "legacy window",
		programs.FileName(profile.Current().WindowProgram) + ".old-20261001120000000": "an earlier window",
		"THIRD-PARTY-NOTICES.md": "notices",
		"unrelated.txt":          "not an installed file",
	} {
		if got := readAll(t, filepath.Join(bin, name)); got != want {
			t.Fatalf("%s in the legacy bin is %q, want %q", name, got, want)
		}
	}
	// What the move put in the program folder is gone, since nothing was there before.
	for _, name := range []string{programs.FileName(profile.Current().CommandProgram), programs.FileName(profile.Current().WindowProgram)} {
		if _, err := os.Lstat(filepath.Join(programsDir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s moved into the program folder survived the restore of a layout that had none", name)
		}
	}
}

func TestAnUncoveredLegacyFolderIsRefusedBeforeAnythingIsChanged(t *testing.T) {
	needsStandalonePrograms(t)
	bin := legacyBin(t)
	a, err := ForPlatform(runtime.GOOS, WithExclusion(testExclusion{})) // does not cover the legacy bin
	if err != nil {
		t.Fatal(err)
	}
	err = a.RefuseUncoveredLegacy(bin)
	if !errors.Is(err, ErrLegacyUncovered) {
		t.Fatalf("programs in a legacy bin the layout does not cover must be refused: %v", err)
	}
	if !strings.Contains(err.Error(), programs.FileName(profile.Current().WindowProgram)) {
		t.Fatalf("the refusal must name what it found: %v", err)
	}
	// A refusal changes nothing.
	if got := readAll(t, filepath.Join(bin, programs.FileName(profile.Current().WindowProgram))); got != "legacy window" {
		t.Fatal("the refusal changed the legacy bin")
	}
	// The same bin is fine once the layout covers it.
	if err := covered(t, bin).RefuseUncoveredLegacy(bin); err != nil {
		t.Fatalf("a covered legacy folder must not be refused: %v", err)
	}
}

func TestLegacyFoldersWithNothingToMoveAreNotAProblem(t *testing.T) {
	a, _ := ForPlatform(runtime.GOOS, WithExclusion(testExclusion{}))
	if err := a.RefuseUncoveredLegacy(filepath.Join(t.TempDir(), "no-such-bin")); err != nil {
		t.Fatalf("a legacy folder that does not exist is not a problem: %v", err)
	}
	empty := t.TempDir()
	put(t, empty, "unrelated.txt", "x", 0o644)
	if err := a.RefuseUncoveredLegacy(empty); err != nil {
		t.Fatalf("a legacy folder with none of the layout's programs is not a problem: %v", err)
	}
}

func TestWithLegacyFolderRefusesBadInput(t *testing.T) {
	if _, err := ForPlatform(runtime.GOOS, WithLegacyFolder("relative/bin")); err == nil {
		t.Fatal("a relative legacy folder must be refused")
	}
	if _, err := ForPlatform(runtime.GOOS, WithLegacyFolder(t.TempDir(), "../x")); err == nil {
		t.Fatal("an extra file that is not a plain name must be refused")
	}
}

func TestTheLegacyCaptureMatchesWhatTheMoveTakesIncludingUnfinishedAndOtherCaseNames(t *testing.T) {
	needsStandalonePrograms(t)
	bin := legacyBin(t)
	p := profile.Current()
	// The move also takes a program's unfinished leftover and matches without regard to case.
	put(t, bin, programs.FileName(p.CommandProgram)+".new", "an unfinished placement", 0o755)
	a := covered(t, bin)
	items, err := a.snapshotItems()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		if it.Kind == KindLegacy {
			got = append(got, it.Name)
		}
	}
	found := false
	for _, n := range got {
		if n == programs.FileName(p.CommandProgram)+".new" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the unfinished leftover the move takes is not captured: %v", got)
	}
	if len(got) != 5 {
		t.Fatalf("expected the two programs, the earlier copy, the notices and the leftover, got %v", got)
	}
	// What the real move takes is a subset of what is captured.
	names := []string{p.CommandProgram, p.WindowProgram}
	moved, _, err := programs.MoveOut(bin, t.TempDir(), names, []string{"THIRD-PARTY-NOTICES.md"})
	if err != nil {
		t.Fatal(err)
	}
	captured := map[string]bool{}
	for _, n := range got {
		captured[strings.ToLower(n)] = true
	}
	for _, m := range moved {
		if !captured[strings.ToLower(m)] {
			t.Fatalf("the move took %s, which the capture would not have put back", m)
		}
	}
}
