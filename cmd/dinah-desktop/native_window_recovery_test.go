package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeWindowRecoversNormalFoundationState(t *testing.T) {
	old := configOverride
	configOverride = t.TempDir()
	t.Cleanup(func() { configOverride = old })
	path := filepath.Join(configOverride, "native-window.json")
	want := nativeWindowState{Width: 1000, Height: 700, X: 50, Y: 60, HasPosition: true}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	want.Version = 1
	got, err := readNativeWindowState()
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	stored, err := os.ReadFile(path)
	if err != nil || string(stored) != string(data) {
		t.Fatalf("read changed the original: %q, %v", stored, err)
	}
}

func TestNativeWindowReadFailureCannotBecomeSaveableState(t *testing.T) {
	old := configOverride
	configOverride = t.TempDir()
	t.Cleanup(func() { configOverride = old })
	if err := os.Mkdir(filepath.Join(configOverride, "native-window.json"), 0700); err != nil {
		t.Fatal(err)
	}
	got, err := readNativeWindowState()
	if err == nil || got.Version == 1 {
		t.Fatalf("failed read produced a saveable placement: %+v, %v", got, err)
	}
}

func TestNativeWindowRecoversUninitializedFoundationState(t *testing.T) {
	old := configOverride
	configOverride = t.TempDir()
	t.Cleanup(func() { configOverride = old })
	path := filepath.Join(configOverride, "native-window.json")
	for _, maximized := range []bool{false, true} {
		data := []byte(`{"version":0,"width":0,"height":0,"x":0,"y":0,"hasPosition":false,"maximized":false}`)
		if maximized {
			data = []byte(`{"version":0,"width":0,"height":0,"x":0,"y":0,"hasPosition":false,"maximized":true}`)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := readNativeWindowState()
		want := nativeWindowState{Version: 1, Width: 1280, Height: 860, Maximized: maximized}
		if err != nil || got != want {
			t.Fatalf("got %+v, %v; want %+v", got, err, want)
		}
		stored, err := os.ReadFile(path)
		if err != nil || string(stored) != string(data) {
			t.Fatalf("read changed the original state: %q, %v", stored, err)
		}
	}
}

func TestNativeWindowRejectsOtherInvalidStates(t *testing.T) {
	old := configOverride
	configOverride = t.TempDir()
	t.Cleanup(func() { configOverride = old })
	for _, data := range []string{
		`{}`,
		`null`,
		`{"unknown":1}`,
		`{"version":null}`,
		`{"version":2,"width":1280,"height":860}`,
		`{"version":1,"width":0,"height":860}`,
		`{"version":0,"width":1280,"height":860}`,
		`{"version":0,"width":0,"height":860,"hasPosition":true}`,
		`{"version":0,"width":40000,"height":860,"hasPosition":true}`,
		`{"version":0,"width":1280,"height":860,"hasPosition":true,"maximized":true}`,
		`{"version":0,"x":42}`,
		`{`,
	} {
		if err := os.WriteFile(filepath.Join(configOverride, "native-window.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := readNativeWindowState(); err == nil || got.Version == 1 {
			t.Fatalf("invalid input produced a saveable placement: %s, %+v, %v", data, got, err)
		}
	}
}

func TestNativeWindowCloseDoesNotOverwriteUnsupportedState(t *testing.T) {
	old := configOverride
	configOverride = t.TempDir()
	t.Cleanup(func() { configOverride = old })
	path := filepath.Join(configOverride, "native-window.json")
	want := `{"version":2,"width":1280,"height":860}`
	if err := os.WriteFile(path, []byte(want), 0600); err != nil {
		t.Fatal(err)
	}
	for _, state := range []nativeWindowState{{}, {Version: 2, Width: 1280, Height: 860}} {
		a := &App{nativeWindow: state, exitConfirmed: true, closeApproved: true}
		if a.beforeClose(context.Background()) {
			t.Fatal("invalid placement prevented close")
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("close replaced unsupported state: %s, %v", got, err)
		}
	}
}
