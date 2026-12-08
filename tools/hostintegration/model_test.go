package hostintegration

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// memory is an in-memory host. It records every entry it writes or deletes, so
// a test can show that an unrelated entry was never touched.
type memory struct {
	entries map[ID]Entry
	touched []ID
}

func newMemory() *memory { return &memory{entries: map[ID]Entry{}} }

func (m *memory) Get(id ID) (Entry, bool, error) { e, ok := m.entries[id]; return e, ok, nil }
func (m *memory) Put(e Entry) error {
	m.entries[e.ID] = e
	m.touched = append(m.touched, e.ID)
	return nil
}
func (m *memory) Delete(id ID) error {
	if id.Kind == KindKey {
		for other := range m.entries {
			if other != id && other.Scope == id.Scope && strings.HasPrefix(other.Path+`\`, id.Path+`\`) {
				return ErrNotEmpty
			}
		}
	}
	delete(m.entries, id)
	m.touched = append(m.touched, id)
	return nil
}
func (m *memory) snapshot() Snapshot {
	s := Snapshot{}
	for k, v := range m.entries {
		s[k] = v
	}
	return s
}

func val(scope, path, name, data string) Entry {
	return Entry{ID: ID{scope, KindValue, path, name}, Type: 1, Data: []byte(data)}
}
func key(scope, path string) Entry { return Entry{ID: ID{Scope: scope, Kind: KindKey, Path: path}} }
func file(scope, path, data string) Entry {
	return Entry{ID: ID{Scope: scope, Kind: KindFile, Path: path}, Data: []byte(data)}
}

func put(m *memory, es ...Entry) {
	for _, e := range es {
		m.entries[e.ID] = e
	}
	m.touched = nil
}

// before is the state of a machine before an installation, with entries the
// installation will not touch.
func before(m *memory) {
	put(m,
		val("env", `Environment`, "Path", `C:\Tools;C:\Old\bin;C:\Other`),
		key("classes", `.md`), key("classes", `.md\OpenWithProgids`),
		val("classes", `.md\OpenWithProgids`, "Other.Document", ""), // unrelated, must survive
		file("menu", "Mine.lnk", "my shortcut to the old program"),
		file("menu", "Unrelated.lnk", "an unrelated shortcut"),
	)
}

// install is what an installation writes: it changes the PATH value, adds a
// registration with its keys and values, adds a shortcut, and rewrites a
// shortcut of the person's to the new program.
func install(m *memory) {
	m.entries[ID{"env", KindValue, `Environment`, "Path"}] = val("env", `Environment`, "Path", `C:\Tools;C:\New;C:\Other`)
	for _, e := range []Entry{
		key("classes", `Applications`), key("classes", `Applications\ed.exe`), key("classes", `Applications\ed.exe\shell`),
		val("classes", `Applications\ed.exe`, "FriendlyAppName", "Editor"),
		val("classes", `Applications\ed.exe\shell`, "", "open"),
		val("classes", `.md\OpenWithProgids`, "Product.Editor.Document", ""),
		file("menu", "Editor.lnk", "editor shortcut"),
		file("menu", "Mine.lnk", "my shortcut, now to the new program"),
	} {
		m.entries[e.ID] = e
	}
	m.touched = nil
}

func TestRollbackRestoresPriorValuesAndAbsenceAndTouchesNothingElse(t *testing.T) {
	m := newMemory()
	before(m)
	s0 := m.snapshot()
	install(m)
	changes := Diff(s0, m.snapshot())
	if len(changes) == 0 {
		t.Fatal("the installation changed nothing")
	}
	actions, err := Rollback(changes, m, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d := Diff(s0, m.snapshot()); len(d) != 0 {
		t.Fatalf("the host is not as it was before the installation: %v", d)
	}
	changed := map[ID]bool{}
	for _, c := range changes {
		changed[c.ID] = true
	}
	for _, id := range m.touched {
		if !changed[id] {
			t.Fatalf("the rollback touched %s, which the installation did not change", id)
		}
	}
	for _, a := range actions {
		if a.Outcome == PreservedChangedSince || a.Outcome == PreservedShared {
			t.Fatalf("nothing changed since, so nothing should be preserved: %+v", a)
		}
	}
	// The unrelated entries are still there, untouched.
	for _, e := range []Entry{val("classes", `.md\OpenWithProgids`, "Other.Document", ""), file("menu", "Unrelated.lnk", "an unrelated shortcut")} {
		if got, ok, _ := m.Get(e.ID); !ok || !got.same(e) {
			t.Fatalf("unrelated entry %s was lost or changed", e.ID)
		}
	}
}

func TestAnEntryTheInstallationDidNotTouchIsNeverTouched(t *testing.T) {
	m := newMemory()
	before(m)
	s0 := m.snapshot()
	install(m)
	changes := Diff(s0, m.snapshot())
	if _, err := Rollback(changes, m, nil); err != nil {
		t.Fatal(err)
	}
	for _, id := range m.touched {
		if id.Path == "Unrelated.lnk" || id.Name == "Other.Document" {
			t.Fatalf("unrelated entry %s was written or deleted", id)
		}
	}
}

func TestChangesMadeAfterTheInstallationAreKept(t *testing.T) {
	m := newMemory()
	before(m)
	s0 := m.snapshot()
	install(m)
	changes := Diff(s0, m.snapshot())
	// The person edits the shortcut the installation rewrote, adds a value to a
	// key the installation created, and adds an unrelated entry.
	m.entries[ID{"menu", KindFile, "Mine.lnk", ""}] = file("menu", "Mine.lnk", "edited by the person")
	m.entries[ID{"classes", KindValue, `Applications\ed.exe`, "Mine"}] = val("classes", `Applications\ed.exe`, "Mine", "kept")
	m.entries[ID{"menu", KindFile, "Later.lnk", ""}] = file("menu", "Later.lnk", "added later")
	actions, err := Rollback(changes, m, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _, _ := m.Get(ID{"menu", KindFile, "Mine.lnk", ""}); string(got.Data) != "edited by the person" {
		t.Fatalf("a shortcut the person edited afterwards was overwritten: %q", got.Data)
	}
	if _, ok, _ := m.Get(ID{"menu", KindFile, "Later.lnk", ""}); !ok {
		t.Fatal("an unrelated entry added later was removed")
	}
	if _, ok, _ := m.Get(ID{"classes", KindValue, `Applications\ed.exe`, "Mine"}); !ok {
		t.Fatal("a value the person added to a created key was removed")
	}
	preserved := map[Outcome]int{}
	for _, a := range actions {
		preserved[a.Outcome]++
	}
	if preserved[PreservedChangedSince] != 1 || preserved[PreservedShared] == 0 {
		t.Fatalf("the report must say what was kept and why: %v", preserved)
	}
	// The installation's own entries are gone.
	for _, id := range []ID{{"menu", KindFile, "Editor.lnk", ""}, {"classes", KindValue, `.md\OpenWithProgids`, "Product.Editor.Document"}} {
		if _, ok, _ := m.Get(id); ok {
			t.Fatalf("%s should have been removed", id)
		}
	}
}

func TestARepeatedRollbackChangesNothing(t *testing.T) {
	m := newMemory()
	before(m)
	s0 := m.snapshot()
	install(m)
	changes := Diff(s0, m.snapshot())
	if _, err := Rollback(changes, m, nil); err != nil {
		t.Fatal(err)
	}
	m.touched = nil
	again, err := Rollback(changes, m, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.touched) != 0 {
		t.Fatalf("a second rollback wrote %v", m.touched)
	}
	for _, a := range again {
		if a.Outcome != AlreadyRestored {
			t.Fatalf("a second rollback must find everything already restored: %+v", a)
		}
	}
}

func TestARollbackInterruptedAtAnyStepFinishesWhenRunAgain(t *testing.T) {
	probe := newMemory()
	before(probe)
	s0 := probe.snapshot()
	install(probe)
	total := len(Diff(s0, probe.snapshot()))
	stop := errors.New("interrupted")
	for k := 1; k < total; k++ {
		t.Run(fmt.Sprintf("after step %d", k), func(t *testing.T) {
			m := newMemory()
			before(m)
			install(m)
			changes := Diff(s0, m.snapshot())
			// The person's later edit must survive the interruption and the resume.
			m.entries[ID{"menu", KindFile, "Later.lnk", ""}] = file("menu", "Later.lnk", "added later")
			_, err := Rollback(changes, m, func(step int) error {
				if step == k {
					return stop
				}
				return nil
			})
			if !errors.Is(err, stop) {
				t.Fatalf("the interruption did not stop the rollback: %v", err)
			}
			if _, err := Rollback(changes, m, nil); err != nil {
				t.Fatal(err)
			}
			got := m.snapshot()
			delete(got, ID{"menu", KindFile, "Later.lnk", ""})
			if d := Diff(s0, got); len(d) != 0 {
				t.Fatalf("after an interruption at step %d and a resume the host is not as it was: %v", k, d)
			}
			if _, ok, _ := m.Get(ID{"menu", KindFile, "Later.lnk", ""}); !ok {
				t.Fatal("the later entry was lost across the interruption")
			}
		})
	}
}

func TestAPriorAbsenceAndAPriorPresenceBothComeBack(t *testing.T) {
	m := newMemory()
	// Before: a value exists that the installation will delete, and one does not exist.
	put(m, val("env", `Environment`, "Gone", "was here"))
	s0 := m.snapshot()
	delete(m.entries, ID{"env", KindValue, `Environment`, "Gone"})
	m.entries[ID{"env", KindValue, `Environment`, "New"}] = val("env", `Environment`, "New", "added")
	if _, err := Rollback(Diff(s0, m.snapshot()), m, nil); err != nil {
		t.Fatal(err)
	}
	if d := Diff(s0, m.snapshot()); len(d) != 0 {
		t.Fatalf("both a deleted and an added value must be reversed: %v", d)
	}
}
