package statefile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestFinishCommittedSaveWhilePendingHeldOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	before, after := []byte(`{"value":"before"}`), []byte(`{"value":"after"}`)
	put(t, path, string(before))
	tx, err := json.Marshal(transaction{Version: 1, Previous: before, Next: after})
	if err != nil {
		t.Fatal(err)
	}
	put(t, path+".pending", string(tx))
	name, err := windows.UTF16PtrFromString(path + ".pending")
	if err != nil {
		t.Fatal(err)
	}
	// CreateFile's documented sharing flags permit reads but deny deletion
	// until this handle closes. This models contention without timing guesses.
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if handle != windows.InvalidHandle {
			windows.CloseHandle(handle)
		}
	})
	if err := finish(path); err != nil {
		t.Fatalf("completed save reported as failure: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(after) {
		t.Fatalf("replacement missing: %s, %v", got, err)
	}
	if _, err := os.Stat(path + ".pending"); err != nil {
		t.Fatalf("pending evidence lost: %v", err)
	}
	got, err = Read(path)
	if err != nil || string(got) != string(after) {
		t.Fatalf("committed read failed under cleanup contention: %s, %v", got, err)
	}
	if err := windows.CloseHandle(handle); err != nil {
		t.Fatal(err)
	}
	handle = windows.InvalidHandle
	got, err = Read(path)
	if err != nil || string(got) != string(after) {
		t.Fatalf("cleanup retry failed: %s, %v", got, err)
	}
	if _, err := os.Stat(path + ".pending"); !os.IsNotExist(err) {
		t.Fatalf("released pending file not cleaned: %v", err)
	}
}

func TestFinishStillReportsReplacementFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	before, after := []byte(`{"value":"before"}`), []byte(`{"value":"after"}`)
	put(t, path, string(before))
	tx, err := json.Marshal(transaction{Version: 1, Previous: before, Next: after})
	if err != nil {
		t.Fatal(err)
	}
	put(t, path+".pending", string(tx))
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)
	if err := finish(path); err == nil {
		t.Fatal("a blocked replacement was reported as success")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(before) {
		t.Fatalf("original changed: %s, %v", got, err)
	}
	if _, err := os.Stat(path + ".pending"); err != nil {
		t.Fatalf("recovery evidence lost: %v", err)
	}
}
