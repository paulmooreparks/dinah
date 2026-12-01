package sessionhost

import (
	"strings"
	"studio/internal/appletcontext"
	"testing"
)

func testVisibleStream() *VisibleTextStream {
	return &VisibleTextStream{Filter: appletcontext.Redact, Overlap: appletcontext.MaxTokenBytes, Prefixes: []string{appletcontext.Prefix}}
}

func TestSnapshotVisibleStreamReplacementAndLimit(t *testing.T) {
	var old, incremental History
	old.InitializeLocked(t.TempDir(), "s", "codex", t.TempDir(), false)
	incremental.InitializeLocked(t.TempDir(), "s", "codex", t.TempDir(), false)
	token := appletcontext.Prefix + strings.Repeat("A", 128) + "." + strings.Repeat("B", 128)
	steps := []struct {
		snapshot bool
		text     string
	}{
		{false, strings.Repeat("x", 4096)}, {false, token[:100]}, {false, token[100:]},
		{false, strings.Repeat("y", maxConversationToolText*2)}, {false, "late"},
		{true, "replacement " + token}, {false, " next"}, {true, "final"},
	}
	for i, step := range steps {
		old.RecordSnapshotToolLocked(false, "s", "c", step.snapshot, "Tool", "in_progress", []string{step.text}, false, appletcontext.Redact)
		incremental.RecordSnapshotToolLocked(false, "s", "c", step.snapshot, "Tool", "in_progress", []string{step.text}, false, appletcontext.Redact, testVisibleStream)
		if got, want := incremental.saved.Messages[0].Text, old.saved.Messages[0].Text; got != want {
			t.Fatalf("step %d: got %q, want %q", i, got, want)
		}
	}
}

func TestVisibleStreamFilterWorkIsBoundedByTail(t *testing.T) {
	maxSeen, bytes := 0, 0
	stream := testVisibleStream()
	stream.Filter = func(s string) string { maxSeen = max(maxSeen, len(s)); bytes += len(s); return appletcontext.Redact(s) }
	raw := ""
	for range 1024 {
		raw += strings.Repeat("x", 64)
		if got := stream.Apply(raw); got != raw {
			t.Fatal("plain text changed")
		}
	}
	if maxSeen > 1024 || bytes > 1024*1024 {
		t.Fatalf("filter rescanned history: max=%d bytes=%d", maxSeen, bytes)
	}
}

func TestSnapshotVisibleStreamStopAndReplacement(t *testing.T) {
	const stop = "[Stop heading]\n"
	filter := func(raw string) string {
		if at := strings.Index(raw, stop); at >= 0 {
			raw = raw[:at]
		}
		return appletcontext.Redact(raw)
	}
	factory := func() *VisibleTextStream {
		return &VisibleTextStream{Filter: filter, Overlap: appletcontext.MaxTokenBytes, Prefixes: []string{appletcontext.Prefix, stop}, Stops: []string{stop}}
	}
	for split := 1; split < len(stop); split++ {
		var h History
		h.InitializeLocked(t.TempDir(), "s", "codex", t.TempDir(), false)
		for _, part := range []string{strings.Repeat("x", 4096), stop[:split], stop[split:], "hidden"} {
			h.RecordSnapshotToolLocked(false, "s", "c", false, "Tool", "in_progress", []string{part}, false, filter, factory)
		}
		if strings.Contains(h.saved.Messages[0].Text, "hidden") {
			t.Fatal("heading stop was lost")
		}
		h.RecordSnapshotToolLocked(false, "s", "c", true, "Tool", "completed", []string{"replacement"}, false, filter, factory)
		if got := h.saved.Messages[0].Text; got != "Tool\nStatus: completed\nreplacement" {
			t.Fatalf("replacement retained stop: %q", got)
		}
	}
}
