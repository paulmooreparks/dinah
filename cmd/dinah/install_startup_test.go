package main

import (
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestStartupFailureLeavesBothInstalledProgramsUntouched(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	info, err := buildinfo.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cli, desktop := filepath.Join(root, "cli"), filepath.Join(root, "desktop")
	relay := filepath.Join(root, "relay")
	writeProgram(t, relay, "existing relay")
	writeProgram(t, cli, "existing command")
	writeProgram(t, desktop, "existing window")
	failed := errors.New("startup failed")
	checked := false
	err = installProgramsChecked([]installProgram{{self, cli}, {self, desktop}, {self, relay}}, info.GoVersion, func() error { checked = true; return failed })
	if !checked || !errors.Is(err, failed) {
		t.Fatalf("checked=%t err=%v", checked, err)
	}
	if readProgram(t, cli) != "existing command" || readProgram(t, desktop) != "existing window" || readProgram(t, relay) != "existing relay" {
		t.Fatal("startup failure replaced installed programs")
	}
}

func TestInstallStartupRequiresARecordedPass(t *testing.T) {
	saved := product
	product.EnvPrefix = "TEST_INSTALL_"
	product.CommandProgram = "test-command"
	product.WindowProgram = "test-window"
	t.Cleanup(func() { product = saved })
	for _, tc := range []struct {
		name, receipt string
		runErr        error
		pass          bool
	}{
		{"passed", `{"passed":true}`, nil, true},
		{"failed", `{"passed":false}`, nil, false},
		{"missing", "", nil, false},
		{"invalid", "{", nil, false},
		{"process-error", `{"passed":true}`, errors.New("browser could not start"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			err := checkInstallStartup("built window", "built command", root, func(cmd *exec.Cmd) error {
				if len(cmd.Args) != 6 || filepath.Base(cmd.Args[1]) != "cold-start-hidden.cjs" {
					t.Fatalf("command: %v", cmd.Args)
				}
				if !filepath.IsAbs(cmd.Args[2]) || !filepath.IsAbs(cmd.Args[3]) {
					t.Fatal("built programs were not made absolute")
				}
				var options map[string]string
				if err := json.Unmarshal([]byte(cmd.Args[5]), &options); err != nil {
					t.Fatal(err)
				}
				if options["command"] != cmd.Args[3] || options["homeVar"] != "TEST_INSTALL_HOME" || options["entryVar"] != "TEST_INSTALL_SHELL_ENTRY_FILE" || options["commandName"] != filepath.Base(options["commandName"]) || options["windowName"] != filepath.Base(options["windowName"]) {
					t.Fatalf("profile isolation: %v", options)
				}
				if tc.receipt != "" {
					if err := os.Mkdir(cmd.Args[4], 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(cmd.Args[4], "receipt.json"), []byte(tc.receipt), 0600); err != nil {
						t.Fatal(err)
					}
				}
				return tc.runErr
			})
			if (err == nil) != tc.pass {
				t.Fatalf("err=%v", err)
			}
		})
	}
}
