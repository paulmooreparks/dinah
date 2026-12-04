package installlayout

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"studio/internal/profile"
	"studio/internal/programs"
)

func TestRetainedCopiesAreReportedSeparatelyAndNeverSatisfyTheComparison(t *testing.T) {
	needsStandalonePrograms(t)
	bin := legacyBin(t)
	a := covered(t, bin)
	programsDir := t.TempDir()
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := a.Snapshot(programsDir, backup); err != nil {
		t.Fatal(err)
	}
	names := []string{profile.Current().CommandProgram, profile.Current().WindowProgram}
	if _, _, err := programs.MoveOut(bin, programsDir, names, []string{"THIRD-PARTY-NOTICES.md"}); err != nil {
		t.Fatal(err)
	}
	// The move put a set-aside copy into the program folder. Before the restore it
	// is only an extra copy, and the exact comparison fails for the right reason.
	rep, err := a.Verify(programsDir, backup)
	if err != nil || rep.Passed {
		t.Fatalf("a moved layout must fail the exact comparison: %+v %v", rep, err)
	}
	if err := a.Restore(backup, programsDir); err != nil {
		t.Fatal(err)
	}
	rep, err = a.Verify(programsDir, backup)
	if err != nil || !rep.Passed {
		t.Fatalf("the restored set must pass: %+v %v", rep, err)
	}
	moved := filepath.Join(programsDir, programs.FileName(profile.Current().WindowProgram)+".old-20261001120000000")
	var found bool
	for _, c := range rep.RetainedCopies {
		if c == moved {
			found = true
		}
	}
	if !found {
		t.Fatalf("the copy the move left in the program folder must be reported: %v", rep.RetainedCopies)
	}
	// A recorded copy, the one in the legacy bin, is part of the backup and is not "extra".
	for _, c := range rep.RetainedCopies {
		if filepath.Dir(c) == bin {
			t.Fatalf("a copy the backup recorded was reported as retained: %s", c)
		}
	}
}

func TestExtraCopiesCannotMakeAnInexactRecoveryPass(t *testing.T) {
	needsStandalonePrograms(t)
	a, err := ForPlatform(runtime.GOOS, WithExclusion(testExclusion{}))
	if err != nil {
		t.Fatal(err)
	}
	a.signature = nil
	programsDir := release(t, a, "v1")
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := a.Snapshot(programsDir, backup); err != nil {
		t.Fatal(err)
	}
	// A different version of the window program is active, and an identical copy of
	// the previous one is lying beside it. The copy must not make the check pass.
	window := programs.FileName(profile.Current().WindowProgram)
	put(t, programsDir, window, "a different active window", 0o755)
	put(t, programsDir, window+".old-20261001120000000", profile.Current().WindowProgram+" v1", 0o755)
	rep, err := a.Verify(programsDir, backup)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Passed {
		t.Fatal("an identical copy beside a different active program must not satisfy the exact inventory comparison")
	}
	if len(rep.RetainedCopies) != 1 {
		t.Fatalf("the copy should be reported as retained: %v", rep.RetainedCopies)
	}
	if _, err := os.Stat(filepath.Join(programsDir, window+".old-20261001120000000")); err != nil {
		t.Fatal("verifying must not touch the copy")
	}
}
