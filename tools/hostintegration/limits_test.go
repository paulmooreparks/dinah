package hostintegration

import "testing"

// A journal compares values. It cannot know who wrote a value, so an
// independent writer that happens to write exactly the value the installer
// wrote is indistinguishable from the installer, and the rollback inverts that
// write too. This test pins the limit so that nothing claims more than it does.
// Establishing the historical owner of a write would need something outside the
// value, such as an identity the system records with the write, and the
// registry and the shortcut files record none.
func TestAnIndependentWriteOfTheIdenticalValueCannotBeToldFromTheInstallers(t *testing.T) {
	m := newMemory()
	before(m)
	r, path := rec(t, m)
	if err := r.Put(file("menu", "Mine.lnk", "retargeted")); err != nil {
		t.Fatal(err)
	}
	// The same value, written again by somebody else.
	m.entries[ID{"menu", KindFile, "Mine.lnk", ""}] = file("menu", "Mine.lnk", "retargeted")
	if _, err := RollbackJournal(path, m, nil); err != nil {
		t.Fatal(err)
	}
	got, _, _ := m.Get(ID{"menu", KindFile, "Mine.lnk", ""})
	if string(got.Data) != "my shortcut to the old program" {
		t.Fatal("this limit is documented: an identical independent write is treated as the installer's and is inverted")
	}
}
