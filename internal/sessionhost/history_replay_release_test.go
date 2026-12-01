package sessionhost

import (
	"runtime"
	"testing"
	"time"
)

// replayReleased reports whether the transcript a replay built has been
// collected once FinishReplayLocked set it aside.
func replayReleased(t *testing.T, h *History, finish func()) bool {
	t.Helper()
	released := make(chan struct{})
	runtime.SetFinalizer(h.replay, func(*Transcript) { close(released) })
	finish()
	for i := 0; i < 20; i++ {
		runtime.GC()
		select {
		case <-released:
			return true
		case <-time.After(10 * time.Millisecond):
		}
	}
	return false
}

func replayHistory(t *testing.T, dir, ws string, extra bool) *History {
	t.Helper()
	var live History
	live.InitializeLocked(dir, "codex:x", "codex", ws, false)
	live.RecordMessageLocked(false, "codex:x", "you", "Run it", false, false)
	live.RecordToolLocked(false, "codex:x", "call", true, "Run", "in_progress", []string{"output"}, false)
	live.RecordToolLocked(false, "codex:x", "call", false, "", "completed", []string{"done"}, false)
	live.FinishReplayLocked(dir, true)

	h := &History{}
	h.InitializeLocked(dir, "codex:x", "codex", ws, true)
	h.RecordMessageLocked(true, "codex:x", "you", "Run it", false, false)
	h.RecordToolLocked(true, "codex:x", "call", true, "Run", "in_progress", []string{"output"}, false)
	h.RecordToolLocked(true, "codex:x", "call", false, "", "completed", []string{"done"}, false)
	if extra {
		h.RecordToolLocked(true, "codex:x", "open", true, "Open", "in_progress", []string{"partial"}, false)
	}
	return h
}

// A replay that the saved copy already represents is set aside, and nothing
// keeps it reachable afterwards, so a reopened chat holds one copy of its
// history rather than two.
func TestFinishReplayReleasesARepresentedReplay(t *testing.T) {
	dir, ws := t.TempDir(), t.TempDir()
	h := replayHistory(t, dir, ws, false)
	saved := h.saved
	if !replayReleased(t, h, func() { h.FinishReplayLocked(dir, true) }) {
		t.Fatal("the replay transcript is still reachable after the replay finished")
	}
	if h.saved != saved || h.replay != nil {
		t.Fatal("the saved copy changed")
	}
	for tr := range h.tools {
		if tr != h.saved {
			t.Fatal("a tool row map is keyed by a transcript other than the saved copy")
		}
	}
}

// A replay that becomes the saved copy keeps its tool rows, so a call still
// running when the replay ended gets its ending in the same place as before.
func TestFinishReplayKeepsRowsOfAReplayThatBecomesTheSavedCopy(t *testing.T) {
	dir, ws := t.TempDir(), t.TempDir()
	h := replayHistory(t, dir, ws, true)
	h.FinishReplayLocked(dir, true)
	if len(h.tools) != 1 || h.tools[h.saved]["open"] == nil {
		t.Fatalf("want only the saved copy's tool rows, with the running call; got %d maps", len(h.tools))
	}
	h.RecordToolLocked(false, "codex:x", "open", false, "", "completed", []string{"closed"}, false)
	got := h.saved.Messages
	want := []string{"Run it", "Run\nStatus: in_progress\noutput", "Status: completed\ndone", "Open\nStatus: in_progress\npartial", "Status: completed\nclosed"}
	if len(got) != len(want) {
		t.Fatalf("rows %d, want %d: %#v", len(got), len(want), got)
	}
	for i, m := range got {
		if m.Text != want[i] {
			t.Errorf("row %d = %q, want %q", i, m.Text, want[i])
		}
	}
	if tr, err := ReadTranscript(dir, "codex:x"); err != nil || len(tr.Messages) != len(want)-1 {
		t.Fatalf("saved file after replay: %v", err)
	}
}
