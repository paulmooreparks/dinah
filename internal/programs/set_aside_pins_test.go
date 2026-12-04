package programs

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// copies makes an invented program folder holding three copies of two
// programs: the newest of each, which the service always keeps, and two older
// ones. It returns the folder and the names, oldest first.
func copies(t *testing.T) (string, map[string]string) {
	dir := t.TempDir()
	names := map[string]string{
		"window-oldest":  FileName("window") + ".old-20261101120000000",
		"window-older":   FileName("window") + ".old-20261102120000000",
		"window-newest":  FileName("window") + ".old-20261103120000000",
		"editor-older":   FileName("editor") + ".old-20261101120000000",
		"editor-newest":  FileName("editor") + ".old-20261103120000000",
		"window-current": FileName("window"),
	}
	for key, name := range names {
		writeProgram(t, filepath.Join(dir, name), key)
	}
	return dir, names
}

func present(t *testing.T, dir, name string) bool {
	_, err := os.Lstat(filepath.Join(dir, name))
	return err == nil
}

func TestAPinnedCopySurvivesTheSweepAndUnrelatedCopiesDoNot(t *testing.T) {
	requireRemoval(t)
	dir, n := copies(t)
	if err := PinSetAside(dir, "generation-1", []string{n["window-oldest"], n["editor-older"]}); err != nil {
		t.Fatal(err)
	}
	result, err := NewSetAsideService(dir, []string{"window", "editor"}).Sweep()
	if err != nil {
		t.Fatal(err)
	}
	// The only copy the sweep may remove is window's unpinned older one.
	if result.Removed != 1 {
		t.Fatalf("sweep removed %d copies, want 1: %+v", result.Removed, result)
	}
	for key, want := range map[string]bool{
		"window-oldest": true, "window-older": false, "window-newest": true,
		"editor-older": true, "editor-newest": true, "window-current": true,
	} {
		if got := present(t, dir, n[key]); got != want {
			t.Fatalf("%s present=%v, want %v", key, got, want)
		}
	}
}

func TestAPinnedCopyIsRefusedWhenAPersonSelectsIt(t *testing.T) {
	requireRemoval(t)
	dir, n := copies(t)
	if err := PinSetAside(dir, "generation-1", []string{n["window-oldest"]}); err != nil {
		t.Fatal(err)
	}
	service := NewSetAsideService(dir, []string{"window", "editor"})
	files, err := service.scan()
	if err != nil {
		t.Fatal(err)
	}
	var pinnedID, olderID string
	for _, f := range files {
		switch f.Name {
		case n["window-oldest"]:
			pinnedID = f.ID
			if f.CanRemove || f.ReasonCode != "pinned_for_recovery" {
				t.Fatalf("a pinned copy must show why it stays: %+v", f)
			}
		case n["window-older"]:
			olderID = f.ID
			if !f.CanRemove {
				t.Fatalf("an unpinned older copy must stay removable: %+v", f)
			}
		}
	}
	result, err := service.Remove(RemoveSetAsideInput{IDs: []string{pinnedID, olderID}})
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, r := range result.Items {
		states[r.ID] = r.State + "/" + r.ReasonCode
	}
	if states[pinnedID] != "refused/pinned_for_recovery" || states[olderID] != "removed/" {
		t.Fatalf("results %v", states)
	}
	if !present(t, dir, n["window-oldest"]) || present(t, dir, n["window-older"]) {
		t.Fatal("the files do not match the results")
	}
}

func TestReleasingAGenerationReturnsItsCopiesToTheOrdinaryRules(t *testing.T) {
	requireRemoval(t)
	dir, n := copies(t)
	if err := PinSetAside(dir, "g1", []string{n["window-oldest"]}); err != nil {
		t.Fatal(err)
	}
	if err := PinSetAside(dir, "g2", []string{n["window-oldest"]}); err != nil {
		t.Fatal(err)
	}
	service := NewSetAsideService(dir, []string{"window", "editor"})
	if err := UnpinSetAside(dir, "g1"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Sweep(); err != nil {
		t.Fatal(err)
	}
	if !present(t, dir, n["window-oldest"]) {
		t.Fatal("a copy still pinned by another generation was removed")
	}
	if err := UnpinSetAside(dir, "g2"); err != nil {
		t.Fatal(err)
	}
	if present(t, dir, pinsFile) {
		t.Fatal("the pin file should be gone once nothing is pinned")
	}
	if _, err := service.Sweep(); err != nil {
		t.Fatal(err)
	}
	if present(t, dir, n["window-oldest"]) {
		t.Fatal("a released copy should follow the ordinary rules and go")
	}
	if err := UnpinSetAside(dir, "never-pinned"); err != nil {
		t.Fatalf("releasing an unpinned generation is not an error: %v", err)
	}
}

func TestADamagedPinFileStopsAllRemoval(t *testing.T) {
	dir, n := copies(t)
	if err := os.WriteFile(filepath.Join(dir, pinsFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	service := NewSetAsideService(dir, []string{"window", "editor"})
	if _, err := service.Sweep(); err == nil {
		t.Fatal("a sweep must refuse to run when the pins cannot be read")
	}
	if _, err := service.List(); err == nil {
		t.Fatal("the list must report that the pins cannot be read")
	}
	for key, name := range n {
		if !present(t, dir, name) {
			t.Fatalf("%s was removed although the pins could not be read", key)
		}
	}
}

func TestPinsRefuseAnythingThatIsNotAPlainExistingCopyName(t *testing.T) {
	dir, n := copies(t)
	for _, bad := range [][]string{{}, {""}, {"../x"}, {"sub/x"}, {`a\b`}, {"absent.old-20261101120000000"}, {pinsFile}} {
		if err := PinSetAside(dir, "g", bad); err == nil {
			t.Fatalf("pin of %q must be refused", bad)
		}
	}
	for _, g := range []string{"", "bad\nid"} {
		if err := PinSetAside(dir, g, []string{n["window-oldest"]}); err == nil {
			t.Fatalf("generation %q must be refused", g)
		}
	}
	if present(t, dir, pinsFile) {
		t.Fatal("a refused pin must not leave a pin file")
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.old-20261101120000000"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := PinSetAside(dir, "g", []string{"folder.old-20261101120000000"}); err == nil {
		t.Fatal("a folder is not a copy and must not be pinned")
	}
}

func TestThePinFileIsNeverListedAsACopy(t *testing.T) {
	dir, n := copies(t)
	if err := PinSetAside(dir, "g", []string{n["window-oldest"]}); err != nil {
		t.Fatal(err)
	}
	list, err := NewSetAsideService(dir, []string{"window", "editor"}).List()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Items {
		if item.Name == pinsFile {
			t.Fatal("the pin file was listed as a set-aside copy")
		}
	}
}

func TestAHoldProtectsEveryCopyOfItsProgramsIncludingOnesMadeAfterwards(t *testing.T) {
	requireRemoval(t)
	dir, n := copies(t)
	if err := HoldSetAside(dir, "generation-1", []string{"window"}); err != nil {
		t.Fatal(err)
	}
	// An installation replaces the window program after the hold was placed.
	writeProgram(t, filepath.Join(dir, FileName("window")+".old-20261104120000000"), "made after the hold")
	service := NewSetAsideService(dir, []string{"window", "editor"})
	if _, err := service.Sweep(); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"window-oldest", "window-older", "window-newest"} {
		if !present(t, dir, n[key]) {
			t.Fatalf("%s was removed although its program was held", key)
		}
	}
	if !present(t, dir, FileName("window")+".old-20261104120000000") {
		t.Fatal("a copy made after the hold was removed")
	}
	// The editor was not held, so its older copy follows the ordinary rules.
	if present(t, dir, n["editor-older"]) {
		t.Fatal("a program that was not held should follow the ordinary rules")
	}
	files, err := service.scan()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Program == "window" && f.ReasonCode != "held_for_recovery" {
			t.Fatalf("a held copy must say why it stays: %+v", f)
		}
	}
}

func TestReleasingAHoldLeavesItsPinsAndUnpinningReleasesBoth(t *testing.T) {
	requireRemoval(t)
	dir, n := copies(t)
	if err := HoldSetAside(dir, "g", []string{"window"}); err != nil {
		t.Fatal(err)
	}
	if err := PinSetAside(dir, "g", []string{n["window-oldest"]}); err != nil {
		t.Fatal(err)
	}
	if err := ReleaseHold(dir, "g"); err != nil {
		t.Fatal(err)
	}
	service := NewSetAsideService(dir, []string{"window", "editor"})
	if _, err := service.Sweep(); err != nil {
		t.Fatal(err)
	}
	if !present(t, dir, n["window-oldest"]) || present(t, dir, n["window-older"]) {
		t.Fatal("after the hold is released only the pinned copy should remain of the older ones")
	}
	// A hold and a pin of one generation are released together by Unpin.
	if err := HoldSetAside(dir, "g", []string{"window"}); err != nil {
		t.Fatal(err)
	}
	if err := UnpinSetAside(dir, "g"); err != nil {
		t.Fatal(err)
	}
	if present(t, dir, pinsFile) {
		t.Fatal("nothing is pinned or held, so the pin file should be gone")
	}
}

func TestAnInterruptedGenerationKeepsEverythingRetained(t *testing.T) {
	dir, n := copies(t)
	// The hold is placed, then the installer stops before it pins anything.
	if err := HoldSetAside(dir, "interrupted", []string{"window", "editor"}); err != nil {
		t.Fatal(err)
	}
	service := NewSetAsideService(dir, []string{"window", "editor"})
	for i := 0; i < 3; i++ {
		if _, err := service.Sweep(); err != nil {
			t.Fatal(err)
		}
	}
	for key, name := range n {
		if !present(t, dir, name) {
			t.Fatalf("%s was removed after an interrupted generation", key)
		}
	}
}

func TestHoldsRefuseBadInput(t *testing.T) {
	dir, _ := copies(t)
	for _, bad := range [][]string{{}, {""}, {"../x"}, {"a/b"}} {
		if err := HoldSetAside(dir, "g", bad); err == nil {
			t.Fatalf("hold of %q must be refused", bad)
		}
	}
	if err := HoldSetAside(dir, "", []string{"window"}); err == nil {
		t.Fatal("an empty generation must be refused")
	}
	if err := ReleaseHold(dir, "never-held"); err != nil {
		t.Fatalf("releasing a hold that does not exist is not an error: %v", err)
	}
}

// requireRemoval skips a test that watches a copy being removed. The set-aside
// service removes copies only on Windows, where it can do so safely against a
// running program, and elsewhere it reports every copy as unsupported, so a
// sweep or a manual removal cannot show whether a pin or a hold protected one.
func requireRemoval(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("the set-aside service removes copies only on Windows")
	}
}
