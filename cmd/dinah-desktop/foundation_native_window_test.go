package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"studio/internal/foundation"
	"testing"
)

func TestFoundationConstructorRestoresNativeWindow(t *testing.T) {
	old := configOverride
	configOverride = t.TempDir()
	t.Cleanup(func() { configOverride = old })
	if err := foundation.InitFresh(context.Background(), configOverride); err != nil {
		t.Fatal(err)
	}
	want := nativeWindowState{Version: 1, Width: 1340, Height: 900, X: 42, Y: 34, HasPosition: true, Maximized: true}
	data, _ := json.Marshal(want)
	if err := os.WriteFile(filepath.Join(configOverride, "native-window.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	a := newFoundationApp()
	defer a.foundation.Close()
	defer a.queueStore.Close()
	if a.startupErr != nil {
		t.Fatal(a.startupErr)
	}
	if a.nativeWindow != want {
		t.Fatalf("native placement=%+v, want %+v", a.nativeWindow, want)
	}
}
