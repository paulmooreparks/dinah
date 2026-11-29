//go:build windows

package main

import (
	"context"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// The full Windows Go gate runs the wrapper contracts once, on isolated locks.
func TestBoundedTestLockContracts(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "node", "--test", "scripts/with-test-lock.test.mjs")
	command.Dir = "../.."
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("test-lock contracts: %v\n%s", err, output)
	}
}
