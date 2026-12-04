package main

import (
	"os"
	"path/filepath"
	"testing"

	"studio/internal/programs"
)

// moveInstallation installs the window from the earlier bin at start. Its only
// protection is that it does nothing when a home or program folder override is
// set, which is how every check and rehearsal runs. No transaction, deferral or
// confirmation wraps it in ordinary mode (docs/review/installer-mutation-paths-2026-12-04.md,
// finding F4). These tests pin the guard for each override on its own, since a
// check that sets only one must not install anything.
func TestAutomaticMoveDoesNothingWhenAnyFolderOverrideIsSet(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"only the home override", map[string]string{product.HomeVar(): "HOME"}},
		{"only the program folder override", map[string]string{programs.FolderVar(product): "PROGRAMS"}},
		{"both overrides", map[string]string{product.HomeVar(): "HOME", programs.FolderVar(product): "PROGRAMS"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			// Neither override is empty, so the guard's test of the environment sees it set.
			for k, v := range tc.env {
				t.Setenv(k, filepath.Join(base, v))
			}
			// Clear whichever is not part of the case, since the test process may have one.
			for _, k := range []string{product.HomeVar(), programs.FolderVar(product)} {
				if _, ok := tc.env[k]; !ok {
					t.Setenv(k, "")
				}
			}
			earlier := filepath.Join(base, "earlier-bin")
			if err := os.MkdirAll(earlier, 0o755); err != nil {
				t.Fatal(err)
			}
			self := filepath.Join(earlier, programs.FileName(product.WindowProgram))
			if err := os.WriteFile(self, []byte("an earlier window"), 0o755); err != nil {
				t.Fatal(err)
			}
			installedDir := filepath.Join(base, "program-folder-that-does-not-exist")
			installed := filepath.Join(installedDir, programs.FileName(product.WindowProgram))

			a := &App{}
			a.moveInstallation(self, installed)

			if _, err := os.Stat(installedDir); !os.IsNotExist(err) {
				t.Fatalf("the program folder was created, so the move acted although an override was set: %v", err)
			}
			if a.update != nil {
				t.Fatal("the update state was set, so the move acted although an override was set")
			}
			if b, _ := os.ReadFile(self); string(b) != "an earlier window" {
				t.Fatal("the earlier window was changed")
			}
		})
	}
}
