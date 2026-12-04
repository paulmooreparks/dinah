package main

import (
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"studio/internal/foundation"
)

// These controls run the unchanged hidden cold-start check against real built programs.
func TestInstallStartupFoundationProfiles(t *testing.T) {
	desktop, command := os.Getenv("DINAH_INSTALL_TEST_DESKTOP"), os.Getenv("DINAH_INSTALL_TEST_COMMAND")
	if desktop == "" || command == "" {
		t.Skip("set DINAH_INSTALL_TEST_DESKTOP and DINAH_INSTALL_TEST_COMMAND to built programs")
	}
	t.Chdir(filepath.Join("..", ".."))
	caseRoot := func(t *testing.T, name string) string {
		t.Helper()
		if root := os.Getenv("DINAH_INSTALL_TEST_OUTPUT"); root != "" {
			root = filepath.Join(root, name)
			if err := os.Mkdir(root, 0700); err != nil {
				t.Fatal(err)
			}
			return root
		}
		return t.TempDir()
	}
	t.Run("seeded-home-starts", func(t *testing.T) {
		if err := checkInstallStartup(desktop, command, caseRoot(t, "seeded"), (*exec.Cmd).Run); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("unmarked-home-refused", func(t *testing.T) {
		out := filepath.Join(caseRoot(t, "unmarked"), "startup")
		options, err := json.Marshal(map[string]string{"command": command})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("node", filepath.Join("cmd", "dinah-desktop", "frontend", "e2e", "cold-start-hidden.cjs"), desktop, command, out, string(options))
		output, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("unmarked home passed startup: %s", output)
		}
		log, err := os.ReadFile(filepath.Join(out, "desktop.log"))
		if err != nil || !strings.Contains(string(log), "a marked fresh foundation profile is required") {
			t.Fatalf("missing normal profile refusal: %v\n%s\n%s", err, log, output)
		}
		if err := foundation.CheckProfile(filepath.Join(out, "home")); err == nil {
			t.Fatal("startup initialized an unmarked home")
		}
	})
}

func TestInstallStartupRefusesPopulatedTestHome(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "startup-home")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(home, "keep.txt")
	writeProgram(t, sentinel, "unchanged")
	err := checkInstallStartup("window", "command", root, func(*exec.Cmd) error {
		t.Fatal("startup ran after initialization failed")
		return nil
	})
	if !errors.Is(err, foundation.ErrProfileFormat) || readProgram(t, sentinel) != "unchanged" {
		t.Fatalf("populated home changed or accepted: %v", err)
	}
}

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
				if err := foundation.CheckProfile(options["preparedHome"]); err != nil {
					t.Fatalf("startup home was not initialized: %v", err)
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
