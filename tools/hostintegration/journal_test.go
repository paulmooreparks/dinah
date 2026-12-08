package hostintegration

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func journalPath(t *testing.T) string { return filepath.Join(t.TempDir(), "journal.jsonl") }

func rec(t *testing.T, h Applier) (*Recorder, string) {
	p := journalPath(t)
	r, err := NewRecorder(h, p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r, p
}

func TestAnIndependentWriterBetweenTheSnapshotsIsPreservedByTheJournal(t *testing.T) {
	m := newMemory()
	before(m)
	s0 := m.snapshot()
	r, path := rec(t, m)

	// The installer works through its recorder. While it runs, an independent
	// writer changes an unrelated shortcut and registers an unrelated value.
	if err := r.Put(val("env", `Environment`, "Path", `C:\Tools;C:\New;C:\Other`)); err != nil {
		t.Fatal(err)
	}
	m.entries[ID{"menu", KindFile, "Unrelated.lnk", ""}] = file("menu", "Unrelated.lnk", "edited by an independent writer")
	m.entries[ID{"classes", KindValue, `.md\OpenWithProgids`, "Other.Registered"}] = val("classes", `.md\OpenWithProgids`, "Other.Registered", "")
	if err := r.Put(file("menu", "Editor.lnk", "editor shortcut")); err != nil {
		t.Fatal(err)
	}
	if err := r.Put(file("menu", "Mine.lnk", "now to the new program")); err != nil {
		t.Fatal(err)
	}
	s1 := m.snapshot()

	// The snapshot difference is a useful observation: it shows all the changes,
	// the independent writer's included.
	diff := Diff(s0, s1)
	var sawWriter bool
	for _, c := range diff {
		if c.ID.Path == "Unrelated.lnk" {
			sawWriter = true
		}
	}
	if !sawWriter {
		t.Fatal("the observation should show the independent writer's change too")
	}

	// Inverting the journal keeps the independent writer's changes.
	if _, err := RollbackJournal(path, m, nil); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := m.Get(ID{"menu", KindFile, "Unrelated.lnk", ""}); string(got.Data) != "edited by an independent writer" {
		t.Fatalf("the independent writer's edit was undone: %q", got.Data)
	}
	if _, ok, _ := m.Get(ID{"classes", KindValue, `.md\OpenWithProgids`, "Other.Registered"}); !ok {
		t.Fatal("the independent writer's registration was removed")
	}
	// The installer's own writes are reversed.
	for _, id := range []ID{{"menu", KindFile, "Editor.lnk", ""}} {
		if _, ok, _ := m.Get(id); ok {
			t.Fatalf("%s should have been removed", id)
		}
	}
	if got, _, _ := m.Get(ID{"menu", KindFile, "Mine.lnk", ""}); string(got.Data) != "my shortcut to the old program" {
		t.Fatalf("a shortcut the installer rewrote was not put back: %q", got.Data)
	}
	if got, _, _ := m.Get(ID{"env", KindValue, `Environment`, "Path"}); string(got.Data) != `C:\Tools;C:\Old\bin;C:\Other` {
		t.Fatalf("the PATH was not put back: %q", got.Data)
	}
}

func TestInvertingTheSnapshotDifferenceWouldUndoTheIndependentWriter(t *testing.T) {
	// This pins why the journal is the authority: a snapshot difference cannot
	// tell the installer's writes from anyone else's.
	m := newMemory()
	before(m)
	s0 := m.snapshot()
	m.entries[ID{"menu", KindFile, "Unrelated.lnk", ""}] = file("menu", "Unrelated.lnk", "edited by an independent writer")
	if _, err := Rollback(Diff(s0, m.snapshot()), m, nil); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := m.Get(ID{"menu", KindFile, "Unrelated.lnk", ""}); string(got.Data) != "an unrelated shortcut" {
		t.Fatal("a snapshot-difference rollback is expected to revert an independent write; the journal exists because it does")
	}
}

func TestAWriterWhoChangesAnEntryBeforeTheInstallerWritesItIsKept(t *testing.T) {
	m := newMemory()
	before(m)
	r, path := rec(t, m)
	// The person edits the shortcut, and then the installer rewrites it. The
	// state just before the installer's write includes the person's edit.
	m.entries[ID{"menu", KindFile, "Mine.lnk", ""}] = file("menu", "Mine.lnk", "edited by the person first")
	if err := r.Put(file("menu", "Mine.lnk", "retargeted by the installer")); err != nil {
		t.Fatal(err)
	}
	if _, err := RollbackJournal(path, m, nil); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := m.Get(ID{"menu", KindFile, "Mine.lnk", ""}); string(got.Data) != "edited by the person first" {
		t.Fatalf("the person's earlier edit was lost: %q", got.Data)
	}
}

func TestAWriterWhoChangesAnEntryAfterTheInstallerWritesItIsKept(t *testing.T) {
	m := newMemory()
	before(m)
	r, path := rec(t, m)
	if err := r.Put(file("menu", "Mine.lnk", "retargeted by the installer")); err != nil {
		t.Fatal(err)
	}
	m.entries[ID{"menu", KindFile, "Mine.lnk", ""}] = file("menu", "Mine.lnk", "edited by someone afterwards")
	actions, err := RollbackJournal(path, m, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _, _ := m.Get(ID{"menu", KindFile, "Mine.lnk", ""}); string(got.Data) != "edited by someone afterwards" {
		t.Fatalf("a later edit was overwritten: %q", got.Data)
	}
	if len(actions) != 1 || actions[0].Outcome != PreservedChangedSince {
		t.Fatalf("the report must say the change was kept: %+v", actions)
	}
}

func TestTheJournalCreatesAndRemovesOnlyTheKeysTheInstallationMade(t *testing.T) {
	m := newMemory()
	put(m, key("classes", `Applications`)) // exists already, so it is not the installation's
	r, path := rec(t, m)
	if err := r.Put(val("classes", `Applications\ed.exe\shell\open\command`, "", "open it")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{`Applications\ed.exe`, `Applications\ed.exe\shell`, `Applications\ed.exe\shell\open`, `Applications\ed.exe\shell\open\command`} {
		if _, ok, _ := m.Get(ID{Scope: "classes", Kind: KindKey, Path: p}); !ok {
			t.Fatalf("the key %s was not created", p)
		}
	}
	// The person adds a value to a key the installation created.
	m.entries[ID{"classes", KindValue, `Applications\ed.exe`, "Mine"}] = val("classes", `Applications\ed.exe`, "Mine", "kept")
	if _, err := RollbackJournal(path, m, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := m.Get(ID{Scope: "classes", Kind: KindKey, Path: `Applications`}); !ok {
		t.Fatal("a key that existed before the installation was removed")
	}
	if _, ok, _ := m.Get(ID{Scope: "classes", Kind: KindKey, Path: `Applications\ed.exe\shell\open\command`}); ok {
		t.Fatal("a key the installation made, with nothing else in it, should be removed")
	}
	if _, ok, _ := m.Get(ID{"classes", KindValue, `Applications\ed.exe`, "Mine"}); !ok {
		t.Fatal("the person's value in a created key was removed")
	}
	if _, ok, _ := m.Get(ID{Scope: "classes", Kind: KindKey, Path: `Applications\ed.exe`}); !ok {
		t.Fatal("a created key that now holds the person's value must be kept")
	}
}

func TestACutOffLastJournalLineIsIgnoredAndADamagedMiddleLineIsAnError(t *testing.T) {
	p := journalPath(t)
	good := `{"seq":1,"state":"intended","op":"put","id":{"scope":"menu","kind":"file","path":"A.lnk"},"intended":{"id":{"scope":"menu","kind":"file","path":"A.lnk"},"data":"eA=="}}` + "\n"
	if err := os.WriteFile(p, []byte(good+`{"seq":2,"state":"inten`), 0o600); err != nil {
		t.Fatal(err)
	}
	if recs, err := readJournal(p); err != nil || len(recs) != 1 {
		t.Fatalf("a cut-off last line must be ignored: %v %d", err, len(recs))
	}
	if err := os.WriteFile(p, []byte(good+"not json\n"+good), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readJournal(p); err == nil {
		t.Fatal("a damaged line in the middle of a journal is not a cut-off write and must be refused")
	}
}

// The subprocess below is this same test binary, run to perform an
// installation through a recorder and then be killed at a chosen point, which
// is a real process stopping and not an error returned in the same process.
func TestJournalCrashHelper(t *testing.T) {
	if os.Getenv("HOSTINT_HELPER") != "1" {
		t.Skip("runs only as the subprocess of the crash tests")
	}
	dir, journal := os.Getenv("HOSTINT_DIR"), os.Getenv("HOSTINT_JOURNAL")
	point := os.Getenv("HOSTINT_CRASH") // "intent:3" or "apply:3"
	h := NewHost()
	if err := h.AddFolder("menu", dir); err != nil {
		t.Fatal(err)
	}
	r, err := NewRecorder(h, journal)
	if err != nil {
		t.Fatal(err)
	}
	kind, n, _ := strings.Cut(point, ":")
	at, _ := strconv.Atoi(n)
	crash := func(k string) func(int) {
		return func(seq int) {
			// An independent writer edits an unrelated file once the second
			// operation is done, between the installer's writes.
			if k == "apply" && seq == 2 {
				_ = os.WriteFile(filepath.Join(dir, "Unrelated.lnk"), []byte("edited by an independent writer"), 0o644)
			}
			if kind == k && seq == at {
				os.Exit(7)
			}
		}
	}
	r.afterIntent, r.afterApply = crash("intent"), crash("apply")
	steps := []func() error{
		func() error { return r.Put(file("menu", "Mine.lnk", "retargeted")) },
		func() error { return r.Put(file("menu", "Product.lnk", "new")) },
		func() error { return r.Delete(ID{"menu", KindFile, "Old.lnk", ""}) },
		func() error { return r.Put(file("menu", "Editor.lnk", "new")) },
		func() error { return r.Put(file("menu", "Mine.lnk", "retargeted again")) },
	}
	for _, s := range steps {
		if err := s(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAProcessKilledAtAnyPointIsRolledBackFromTheJournalAlone(t *testing.T) {
	for _, kind := range []string{"intent", "apply"} {
		for seq := 1; seq <= 5; seq++ {
			point := kind + ":" + strconv.Itoa(seq)
			t.Run(point, func(t *testing.T) {
				dir := t.TempDir()
				for name, body := range map[string]string{"Mine.lnk": "original", "Old.lnk": "old", "Unrelated.lnk": "unrelated"} {
					if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				journal := filepath.Join(t.TempDir(), "journal.jsonl")
				cmd := exec.Command(os.Args[0], "-test.run=^TestJournalCrashHelper$")
				cmd.Env = append(os.Environ(), "HOSTINT_HELPER=1", "HOSTINT_DIR="+dir, "HOSTINT_JOURNAL="+journal, "HOSTINT_CRASH="+point)
				out, err := cmd.CombinedOutput()
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 7 {
					t.Fatalf("the helper was not killed at %s: %v\n%s", point, err, out)
				}
				h := NewHost()
				if err := h.AddFolder("menu", dir); err != nil {
					t.Fatal(err)
				}
				// No final scan was made; the journal alone is the authority. The
				// rollback is itself interrupted once and run again.
				stop := errors.New("interrupted")
				_, err = RollbackJournal(journal, h, func(step int) error {
					if step == 1 {
						return stop
					}
					return nil
				})
				if err != nil && !errors.Is(err, stop) {
					t.Fatal(err)
				}
				if _, err := RollbackJournal(journal, h, nil); err != nil {
					t.Fatal(err)
				}
				read := func(name string) (string, bool) {
					b, err := os.ReadFile(filepath.Join(dir, name))
					return string(b), err == nil
				}
				if got, _ := read("Mine.lnk"); got != "original" {
					t.Fatalf("Mine.lnk is %q after the rollback", got)
				}
				if got, ok := read("Old.lnk"); !ok || got != "old" {
					t.Fatalf("a file the installer deleted was not restored: %q %v", got, ok)
				}
				for _, added := range []string{"Product.lnk", "Editor.lnk"} {
					if _, ok := read(added); ok {
						t.Fatalf("%s, which the installer added, is still there", added)
					}
				}
				// The independent writer's edit exists only when the crash came after it.
				want := "unrelated"
				if kind == "intent" && seq > 2 || kind == "apply" && seq >= 2 {
					want = "edited by an independent writer"
				}
				if got, _ := read("Unrelated.lnk"); got != want {
					t.Fatalf("Unrelated.lnk is %q, want %q", got, want)
				}
			})
		}
	}
}
