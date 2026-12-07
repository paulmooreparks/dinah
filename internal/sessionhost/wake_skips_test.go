package sessionhost

import (
	"strings"
	"testing"
	"time"
)

// A chat a message waits for that is not woken is written in the log once,
// with why and the chat's state, when it has stayed so for a minute. On
// 7 December 2026 two chats held messages that asked them to work for two and
// three hours, and the log said nothing about either.
func TestAWakeNotMadeIsLoggedOnceAfterAMinute(t *testing.T) {
	var w wakeSkips
	start := time.Date(2026, 12, 7, 12, 16, 0, 0, time.UTC)
	if line, ok := w.note(start, "window-a", "open and idle", "open, idle"); ok {
		t.Fatalf("logged before a minute: %s", line)
	}
	if _, ok := w.note(start.Add(30*time.Second), "window-a", "open and idle", "open, idle"); ok {
		t.Fatal("logged at thirty seconds")
	}
	line, ok := w.note(start.Add(time.Minute), "window-a", "open and idle", "open, idle")
	if !ok || !strings.Contains(line, "window-a") || !strings.Contains(line, "open and idle") || !strings.Contains(line, "open, idle") {
		t.Fatalf("not logged at a minute, or without its reason and state: %q %v", line, ok)
	}
	if _, ok := w.note(start.Add(2*time.Minute), "window-a", "open and idle", "open, idle"); ok {
		t.Fatal("logged twice for the same reason")
	}
	// A new reason starts its own minute and is logged once in its turn.
	if _, ok := w.note(start.Add(3*time.Minute), "window-a", "held by an opening", "closed"); ok {
		t.Fatal("a new reason was logged at once")
	}
	if _, ok := w.note(start.Add(4*time.Minute), "window-a", "held by an opening", "closed"); !ok {
		t.Fatal("a new reason was not logged after its minute")
	}
	// A chat that no longer has a message waiting is forgotten, so a later
	// wait is logged again.
	w.keep(map[string]bool{})
	w.note(start.Add(5*time.Minute), "window-a", "held by an opening", "closed")
	if _, ok := w.note(start.Add(6*time.Minute), "window-a", "held by an opening", "closed"); !ok {
		t.Fatal("a later wait was not logged")
	}
}
