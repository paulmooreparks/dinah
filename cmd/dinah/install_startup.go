package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"studio/internal/acp"
	"studio/internal/foundation"
	"studio/internal/programs"
)

// checkInstallStartup runs the existing cold-start check against the built
// programs with a fresh isolated home, before either installed file changes.
func checkInstallStartup(desktop, command, scratch string, run func(*exec.Cmd) error) error {
	desktop, err := filepath.Abs(desktop)
	if err != nil {
		return err
	}
	command, err = filepath.Abs(command)
	if err != nil {
		return err
	}
	out := filepath.Join(scratch, "startup")
	home, err := filepath.Abs(filepath.Join(scratch, "startup-home"))
	if err != nil {
		return err
	}
	// Use the same empty-profile initialization API as the foundation fixture.
	if err := foundation.InitFresh(context.Background(), home); err != nil {
		return fmt.Errorf("hidden startup home: %w", err)
	}
	options, err := json.Marshal(map[string]string{
		"preparedHome": home,
		"command":      command,
		"commandName":  programs.FileName(product.CommandProgram),
		"windowName":   programs.FileName(product.WindowProgram),
		"homeVar":      product.HomeVar(),
		"entryVar":     product.ShellEntryVar(),
	})
	if err != nil {
		return err
	}
	script := filepath.Join("cmd", "dinah-desktop", "frontend", "e2e", "cold-start-hidden.cjs")
	// The stand-in-agent argument is required by the existing check's
	// interface but is never launched by a cold-start check.
	cmd := exec.Command("node", script, desktop, command, out, string(options))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	acp.HideWindow(cmd)
	if err := run(cmd); err != nil {
		return fmt.Errorf("hidden startup check: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "receipt.json"))
	if err != nil {
		return fmt.Errorf("hidden startup receipt: %w", err)
	}
	var receipt struct {
		Passed bool `json:"passed"`
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		return fmt.Errorf("hidden startup receipt: %w", err)
	}
	if !receipt.Passed {
		return fmt.Errorf("hidden startup check did not pass; see %s", out)
	}
	return nil
}
