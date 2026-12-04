package main

import (
	"os"
	"slices"
	"testing"

	"studio/internal/foundation"
)

func TestFoundationShellStateDoesNotInitializeServices(t *testing.T) {
	old := configOverride
	configOverride = t.TempDir()
	t.Cleanup(func() { configOverride = old })
	a := &App{foundation: &foundation.Store{}, settings: Settings{Workspace: "C:/Fixture"}}
	state := a.ShellState()
	if !state.Foundation || state.Workspace != "C:/Fixture" || state.PersonName != "" || state.AccountName != "" || a.busService != nil || a.fileAccess.service != nil || a.taskServices.host != nil {
		t.Fatal("shell settings initialized or depended on deferred services")
	}
	files, err := os.ReadDir(configOverride)
	if err != nil || len(files) != 0 {
		t.Fatal("shell settings wrote profile files", err)
	}
	for _, app := range []*App{{}, a} {
		bridge, err := newPageBridge(app, pageMethods)
		if err != nil {
			t.Fatal(err)
		}
		for _, method := range []string{"ShellState", "CompleteShellStartup"} {
			if slices.Contains(bridge.Methods(), method) != (app.foundation != nil) {
				t.Fatal("shell-startup capability does not match the fresh application")
			}
		}
	}
}
