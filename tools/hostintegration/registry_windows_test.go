//go:build windows && hostrehearsal

package hostintegration

import (
	"fmt"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

// testKey makes a private key under the current user and removes it after the
// test. Because that still touches HKEY_CURRENT_USER, this file builds only
// with -tags hostrehearsal on disposable runners and never during ordinary
// go test runs. Nothing outside the private key is read or written.
func testKey(t *testing.T) (*Host, string) {
	base := fmt.Sprintf(`Software\DinahRehearsalTest-%d`, time.Now().UnixNano())
	k, _, err := registry.CreateKey(registry.CURRENT_USER, base, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	k.Close()
	t.Cleanup(func() { deleteTree(base) })
	h := NewHost()
	if err := h.AddRegistry("reg", base); err != nil {
		t.Fatal(err)
	}
	return h, base
}

func deleteTree(path string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return
	}
	subs, _ := k.ReadSubKeyNames(-1)
	k.Close()
	for _, s := range subs {
		deleteTree(path + `\` + s)
	}
	registry.DeleteKey(registry.CURRENT_USER, path)
}

func setStr(t *testing.T, base, sub, name, value string, expand bool) {
	t.Helper()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, base+`\`+sub, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if expand {
		err = k.SetExpandStringValue(name, value)
	} else {
		err = k.SetStringValue(name, value)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestRegistryRollbackKeepsTheTypeOfAnExpandableValueAndRestoresAbsence(t *testing.T) {
	h, base := testKey(t)
	// A user PATH, as it is: an expandable string, with entries to keep.
	setStr(t, base, `Environment`, "Path", `%USERPROFILE%\bin;C:\Old\bin;C:\Other`, true)
	setStr(t, base, `Classes\.md\OpenWithProgids`, "Other.Document", "", false)
	s0, err := h.Capture()
	if err != nil {
		t.Fatal(err)
	}
	// The installation edits the PATH and registers an application with nested keys.
	setStr(t, base, `Environment`, "Path", `%USERPROFILE%\bin;C:\New;C:\Other`, true)
	setStr(t, base, `Classes\Applications\ed.exe`, "FriendlyAppName", "Editor", false)
	setStr(t, base, `Classes\Applications\ed.exe\shell\open\command`, "", `"C:\New\ed.exe" "%1"`, false)
	setStr(t, base, `Classes\.md\OpenWithProgids`, "Product.Editor.Document", "", false)
	s1, err := h.Capture()
	if err != nil {
		t.Fatal(err)
	}
	changes := Diff(s0, s1)
	if len(changes) < 6 {
		t.Fatalf("the installation's writes were not observed: %v", changes)
	}
	// The person adds an unrelated value to a key the installation created.
	setStr(t, base, `Classes\Applications\ed.exe`, "Mine", "kept", false)
	if _, err := Rollback(changes, h, nil); err != nil {
		t.Fatal(err)
	}
	got, err := h.Capture()
	if err != nil {
		t.Fatal(err)
	}
	delete(got, ID{"reg", KindValue, `Classes\Applications\ed.exe`, "Mine"})
	delete(got, ID{"reg", KindKey, `Classes\Applications`, ""})
	delete(got, ID{"reg", KindKey, `Classes\Applications\ed.exe`, ""})
	for id := range got {
		if id.Path == `Classes\Applications\ed.exe\shell` || id.Path == `Classes\Applications\ed.exe\shell\open` || id.Path == `Classes\Applications\ed.exe\shell\open\command` {
			t.Fatalf("a key the installation created below the shared key was not removed: %s", id)
		}
	}
	path, ok, _ := h.Get(ID{"reg", KindValue, `Environment`, "Path"})
	if !ok || path.Type != registry.EXPAND_SZ {
		t.Fatalf("the PATH value lost its expandable type: %+v", path)
	}
	// The key the person added to is kept with that value; nothing else of the installation remains.
	if _, ok, _ := h.Get(ID{"reg", KindValue, `Classes\Applications\ed.exe`, "Mine"}); !ok {
		t.Fatal("a value the person added was removed")
	}
	if _, ok, _ := h.Get(ID{"reg", KindValue, `Classes\Applications\ed.exe`, "FriendlyAppName"}); ok {
		t.Fatal("a value the installation added is still there")
	}
	if _, ok, _ := h.Get(ID{"reg", KindValue, `Classes\.md\OpenWithProgids`, "Other.Document"}); !ok {
		t.Fatal("an unrelated registration was lost")
	}
	if _, ok, _ := h.Get(ID{"reg", KindValue, `Classes\.md\OpenWithProgids`, "Product.Editor.Document"}); ok {
		t.Fatal("the installation's registration is still there")
	}
	// A removed value comes back with its data and type.
	if string(path.Data) == "" {
		t.Fatal("the PATH value has no data")
	}
}

func TestRegistryAnIdenticalRollbackRunTwiceChangesNothing(t *testing.T) {
	h, base := testKey(t)
	setStr(t, base, `Environment`, "Path", `C:\A`, false)
	s0, _ := h.Capture()
	setStr(t, base, `Environment`, "Path", `C:\B`, false)
	setStr(t, base, `Classes\X`, "v", "1", false)
	s1, _ := h.Capture()
	changes := Diff(s0, s1)
	if _, err := Rollback(changes, h, nil); err != nil {
		t.Fatal(err)
	}
	again, err := Rollback(changes, h, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range again {
		if a.Outcome != AlreadyRestored {
			t.Fatalf("a second run must find everything restored: %+v", a)
		}
	}
	end, _ := h.Capture()
	if d := Diff(s0, end); len(d) != 0 {
		t.Fatalf("the registry is not as it was: %v", d)
	}
}

func TestRegistryScopeRefusesPathsOutsideTheCurrentUser(t *testing.T) {
	h := NewHost()
	for _, bad := range []string{"", `\Software`, `Software\`, `Software\..\Other`} {
		if err := h.AddRegistry("x"+bad, bad); err == nil {
			t.Fatalf("registry path %q must be refused", bad)
		}
	}
}
