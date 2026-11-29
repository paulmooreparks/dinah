//go:build windows

package main

import (
	"strings"
	"testing"
	"time"
)

func TestWorkerAcceptsRaisedLockBudget(t *testing.T) {
	_, err := run(spec{Command: "invented-missing-lock-command", Milliseconds: float64((2 * time.Hour) / time.Millisecond)})
	if err == nil || strings.Contains(err.Error(), "invalid worker budget") {
		t.Fatalf("raised lock budget was not accepted: %v", err)
	}
}
