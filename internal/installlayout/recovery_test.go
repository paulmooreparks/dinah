package installlayout

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"studio/internal/profile"
	"studio/internal/programs"
)

// release makes a program folder holding every program of the layout and the
// editor, each with bytes that name the version, so an old and a new editor
// can be told apart. The names come from the profile and from the editor's
// own name, none of them spelled in the test.
func release(t *testing.T, a *Adapter, version string) string {
	dir := t.TempDir()
	for _, item := range a.ProgramSet() {
		if item.Kind != KindProgram {
			continue
		}
		put(t, dir, item.InstallPath, item.Name+" "+version, 0o755)
	}
	return dir
}

func readAll(t *testing.T, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// install replaces every program of src into programsDir the way the
// installer does, with programs.Place, which sets the old program aside.
func install(t *testing.T, a *Adapter, src, programsDir string) {
	for _, item := range a.ProgramSet() {
		if item.Kind != KindProgram {
			continue
		}
		if err := programs.Place(filepath.Join(src, item.InstallPath), filepath.Join(programsDir, item.InstallPath)); err != nil {
			t.Fatal(err)
		}
		// The stamps of two installations must differ, or the sweep cannot order them.
		time.Sleep(2 * time.Millisecond)
	}
}

func layoutWithEditor(t *testing.T) (*Adapter, string, string, string) {
	shortcuts := t.TempDir()
	a, err := testAdapter(runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	// Add the editor and two launchables to the same layout.
	editor := profile.Current().WindowProgram + "-editor"
	for _, opt := range []Option{
		WithPrograms(editor),
		WithLaunchable("shortcut", filepath.Join(shortcuts, "Start.lnk")),
		WithLaunchable("added-by-install", filepath.Join(shortcuts, "Added.lnk")),
	} {
		if err := opt(a); err != nil {
			t.Fatal(err)
		}
	}
	return a, editor, filepath.Join(shortcuts, "Start.lnk"), filepath.Join(shortcuts, "Added.lnk")
}

func TestEditorAndLaunchablesAreCapturedAndRestoredWithTheirAbsence(t *testing.T) {
	a, editor, shortcut, added := layoutWithEditor(t)
	programsDir := release(t, a, "v1")
	put(t, programsDir, "unrelated.txt", "not ours", 0o644)
	if err := os.WriteFile(shortcut, []byte("shortcut v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	before, err := a.Snapshot(programsDir, backup)
	if err != nil {
		t.Fatal(err)
	}

	// An installation puts new bytes everywhere, including the editor, rewrites
	// the existing launchable and creates one that was not there.
	install(t, a, release(t, a, "v2"), programsDir)
	if err := os.WriteFile(shortcut, []byte("shortcut v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(added, []byte("added"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, filepath.Join(programsDir, programs.FileName(editor))); got != editor+" v2" {
		t.Fatalf("the editor was not replaced: %q", got)
	}
	bad, err := a.Verify(programsDir, backup)
	if err != nil || bad.Passed {
		t.Fatalf("a replaced set must not verify as the backup: %+v %v", bad, err)
	}

	// A forced rollback puts the previous editor and the rest back, rewrites the
	// launchable and removes the one the installation added.
	if err := a.Restore(backup, programsDir); err != nil {
		t.Fatal(err)
	}
	good, err := a.Verify(programsDir, backup)
	if err != nil || !good.Passed || good.InstalledDigest != before.Digest() {
		t.Fatalf("the restored set must verify as the backup: %+v %v", good, err)
	}
	if got := readAll(t, filepath.Join(programsDir, programs.FileName(editor))); got != editor+" v1" {
		t.Fatalf("the restored editor has the wrong bytes: %q", got)
	}
	if got := readAll(t, shortcut); got != "shortcut v1" {
		t.Fatalf("the restored launchable has the wrong bytes: %q", got)
	}
	if _, err := os.Lstat(added); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a launchable the installation added survived the rollback")
	}
	if readAll(t, filepath.Join(programsDir, "unrelated.txt")) != "not ours" {
		t.Fatal("an unrelated file was touched")
	}
}

func TestAPresenceChangeAloneIsADifference(t *testing.T) {
	a, _, shortcut, added := layoutWithEditor(t)
	programsDir := release(t, a, "v1")
	if err := os.WriteFile(shortcut, []byte("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := a.Snapshot(programsDir, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(added, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := a.Verify(programsDir, backup)
	if err != nil || rep.Passed || len(rep.Differences) != 1 || rep.Differences[0].Reason != "added after" {
		t.Fatalf("a launchable that appeared must be reported: %+v %v", rep, err)
	}
}

func names(files []os.DirEntry) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Name())
	}
	sort.Strings(out)
	return out
}

func TestSetAsideCopiesOfARecoveryGenerationAreTracedPinnedAndSurviveCleanup(t *testing.T) {
	a, editor, _, _ := layoutWithEditor(t)
	programsDir := release(t, a, "v1")
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := a.Snapshot(programsDir, backup); err != nil {
		t.Fatal(err)
	}
	// An unrelated, older copy of the window program that no recovery needs.
	window := profile.Current().WindowProgram
	unrelatedOld := programs.FileName(window) + ".old-20260101120000000"
	put(t, programsDir, unrelatedOld, "an earlier release", 0o755)

	// The installation that the recovery generation protects.
	install(t, a, release(t, a, "v2"), programsDir)
	trace, err := a.PinRecoveryCopies(programsDir, backup, "conversion-1")
	if err != nil {
		t.Fatal(err)
	}
	var programCount int
	for _, item := range a.ProgramSet() {
		if item.Kind == KindProgram {
			programCount++
		}
	}
	if len(trace.Copies) != programCount || len(trace.Unmatched) != 0 {
		t.Fatalf("trace %+v: want one copy per program (%d)", trace, programCount)
	}
	for _, c := range trace.Copies {
		if c == unrelatedOld {
			t.Fatal("an unrelated copy was traced into the generation")
		}
	}
	// Two later installations make the generation's copies older than the
	// newest copies, which is when the ordinary rules would remove them.
	install(t, a, release(t, a, "v3"), programsDir)
	install(t, a, release(t, a, "v4"), programsDir)

	service := programs.NewSetAsideService(programsDir, append(programNamesOf(a), editor))
	if runtime.GOOS != "windows" {
		// The set-aside service removes copies only where it can do so safely
		// against a running program, which is on Windows today. Elsewhere every
		// copy is reported as unsupported, so a sweep removes nothing and the
		// pin cannot be observed through it. The pin's own rules are tested in
		// the programs package, and the trace above is checked on every system.
		t.Skip("the set-aside service removes copies only on Windows, so a sweep cannot be observed here")
	}
	if _, err := service.Sweep(); err != nil {
		t.Fatal(err)
	}
	for _, c := range trace.Copies {
		if _, err := os.Lstat(filepath.Join(programsDir, c)); err != nil {
			t.Fatalf("pinned copy %s did not survive the sweep: %v", c, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(programsDir, unrelatedOld)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("an unrelated older copy should have been swept")
	}

	// A manual removal of a pinned copy is refused too.
	list, err := service.List()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, item := range list.Items {
		if item.Name == trace.Copies[0] {
			if item.CanRemove || item.ReasonCode != "pinned_for_recovery" {
				t.Fatalf("the list must show why a pinned copy stays: %+v", item)
			}
			ids = append(ids, item.ID)
		}
	}
	res, err := service.Remove(programs.RemoveSetAsideInput{IDs: ids})
	if err != nil || len(res.Items) != 1 || res.Items[0].State != "refused" {
		t.Fatalf("manual removal of a pinned copy: %+v %v", res, err)
	}

	// Releasing the generation returns its copies to the ordinary rules.
	if err := programs.UnpinSetAside(programsDir, "conversion-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Sweep(); err != nil {
		t.Fatal(err)
	}
	for _, c := range trace.Copies {
		if _, err := os.Lstat(filepath.Join(programsDir, c)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("released copy %s should follow the ordinary rules and go", c)
		}
	}
	// Whatever was swept, the backup still restores the previous set exactly.
	if err := a.Restore(backup, programsDir); err != nil {
		t.Fatal(err)
	}
	if rep, err := a.Verify(programsDir, backup); err != nil || !rep.Passed {
		t.Fatalf("the backup must restore independently of the copies: %+v %v", rep, err)
	}
	_ = names
}

func programNamesOf(a *Adapter) []string {
	var out []string
	for _, item := range a.ProgramSet() {
		if item.Kind == KindProgram {
			out = append(out, strings.TrimSuffix(item.Name, ".exe"))
		}
	}
	return out
}

func TestTraceMatchesByContentAndName(t *testing.T) {
	a, _, _, _ := layoutWithEditor(t)
	programsDir := release(t, a, "v1")
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := a.Snapshot(programsDir, backup); err != nil {
		t.Fatal(err)
	}
	// A copy with the window's name but other bytes is not part of the generation.
	window := profile.Current().WindowProgram
	put(t, programsDir, programs.FileName(window)+".old-20260101120000000", "other bytes", 0o755)
	trace, err := a.TraceRecoveryCopies(programsDir, backup)
	if err != nil {
		t.Fatal(err)
	}
	if len(trace.Copies) != 0 || len(trace.Unmatched) == 0 {
		t.Fatalf("nothing was replaced, so nothing participates: %+v", trace)
	}
}

func TestStorePairRestoresAndRefusesADamagedBackup(t *testing.T) {
	profileDir := filepath.Join(t.TempDir(), "profile")
	put(t, profileDir, "foundation.db", "store contents v1", 0o600)
	put(t, profileDir, "pictures/abc", "picture", 0o600)
	a, root, err := ForStore(profileDir, WithExclusion(testExclusion{}))
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "store-backup")
	before, err := a.Snapshot(root, backup)
	if err != nil {
		t.Fatal(err)
	}
	// The conversion rewrites the store and adds a file.
	put(t, profileDir, "foundation.db", "store contents CONVERTED", 0o600)
	put(t, profileDir, "converted.marker", "x", 0o600)
	if rep, err := a.Verify(root, backup); err != nil || rep.Passed {
		t.Fatalf("a converted store must not verify as its backup: %+v %v", rep, err)
	}
	if err := a.Restore(backup, root); err != nil {
		t.Fatal(err)
	}
	rep, err := a.Verify(root, backup)
	if err != nil || !rep.Passed || rep.InstalledDigest != before.Digest() {
		t.Fatalf("the restored store must verify: %+v %v", rep, err)
	}
	if readAll(t, filepath.Join(profileDir, "foundation.db")) != "store contents v1" {
		t.Fatal("the store bytes were not restored")
	}
	if _, err := os.Lstat(filepath.Join(profileDir, "converted.marker")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a file the conversion added survived the restore")
	}
	// A damaged store backup is refused and leaves the live store alone.
	put(t, backup, profile.Current().Name+"-never", "", 0o600) // an unrelated file in the backup folder is harmless
	put(t, backup, "profile/foundation.db", "tampered", 0o600)
	put(t, profileDir, "foundation.db", "live after damage", 0o600)
	if err := a.Restore(backup, root); !errors.Is(err, ErrBackupDamaged) {
		t.Fatalf("a damaged store backup must be refused: %v", err)
	}
	if readAll(t, filepath.Join(profileDir, "foundation.db")) != "live after damage" {
		t.Fatal("a refused restore touched the live store")
	}
}
