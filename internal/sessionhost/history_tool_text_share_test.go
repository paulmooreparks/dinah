package sessionhost

import (
	"strings"
	"testing"
	"unsafe"
)

// toolScenarios drive the tool rows through updates that change the title,
// add output, end the call and arrive after the call has ended, through both
// the tool_call path and the snapshot path, with short output, output cut at
// the saved limit and redaction that changes the row text.
var toolScenarios = map[string]func(h *History){
	"update after end": func(h *History) {
		h.RecordToolLocked(false, "s", "a", true, "Terminal", "pending", []string{"first"}, false)
		h.RecordToolLocked(false, "s", "a", false, "", "in_progress", []string{"second"}, false)
		h.RecordToolLocked(false, "s", "a", false, "", "completed", []string{"done"}, false)
		h.RecordToolLocked(false, "s", "a", false, "Run tests", "in_progress", []string{"late"}, false)
		h.RecordToolLocked(false, "s", "a", false, "T", "completed", []string{"again"}, false)
	},
	"title shrinks after a long output": func(h *History) {
		h.RecordToolLocked(false, "s", "a", true, strings.Repeat("t", 900), "pending", []string{strings.Repeat("x", maxConversationToolText)}, false)
		h.RecordToolLocked(false, "s", "a", false, "", "completed", []string{"done"}, false)
		h.RecordToolLocked(false, "s", "a", false, "Short", "in_progress", []string{"more"}, false)
	},
	"interleaved calls": func(h *History) {
		h.RecordToolLocked(false, "s", "a", true, "A", "pending", []string{"a1"}, false)
		h.RecordToolLocked(false, "s", "b", true, "B", "pending", []string{"b1"}, false)
		h.RecordToolLocked(false, "s", "a", false, "", "in_progress", []string{"a2"}, false)
		h.RecordToolLocked(false, "s", "b", false, "", "completed", []string{"b2"}, false)
		h.RecordToolLocked(false, "s", "a", false, "", "completed", nil, false)
		h.RecordToolLocked(false, "s", "b", false, "B again", "in_progress", []string{"b3"}, false)
	},
	"snapshot after end": func(h *History) {
		plain := func(s string) string { return s }
		h.RecordSnapshotToolLocked(false, "s", "c", false, "Shell", "in_progress", []string{"one"}, false, plain)
		h.RecordSnapshotToolLocked(false, "s", "c", false, "", "", []string{"two"}, false, plain)
		h.RecordSnapshotToolLocked(false, "s", "c", true, "", "completed", []string{"final"}, false, plain)
		h.RecordSnapshotToolLocked(false, "s", "c", false, "", "", []string{"late"}, false, plain)
		h.RecordSnapshotToolLocked(false, "s", "c", true, "Shell 2", "failed", []string{"replaced"}, false, plain)
	},
	"snapshot redaction and cut": func(h *History) {
		hide := func(s string) string { return strings.ReplaceAll(s, "secret", "[redacted]") }
		h.RecordSnapshotToolLocked(false, "s", "c", false, "Shell", "in_progress", []string{"a secret here"}, false, hide)
		h.RecordSnapshotToolLocked(false, "s", "c", false, "", "", []string{strings.Repeat("y", maxConversationToolText)}, false, hide)
		h.RecordSnapshotToolLocked(false, "s", "c", true, "", "completed", []string{"secret final"}, false, hide)
		h.RecordSnapshotToolLocked(false, "s", "c", false, "", "", []string{"plain late"}, false, hide)
	},
}

func runToolScenario(t *testing.T, share bool, run func(*History)) (*History, []string) {
	t.Helper()
	old := shareToolOutput
	shareToolOutput = share
	defer func() { shareToolOutput = old }()
	var h History
	h.InitializeLocked(t.TempDir(), "s", "claude", t.TempDir(), false)
	run(&h)
	var rows []string
	for _, m := range h.saved.Messages {
		rows = append(rows, m.Role+"|"+m.Text)
	}
	return &h, rows
}

// Sharing a call's output prefix with its row text changes no row, including
// rows rewritten by updates that arrive after the call has ended.
func TestSharedToolOutputLeavesEveryRowAsBefore(t *testing.T) {
	for name, run := range toolScenarios {
		_, want := runToolScenario(t, false, run)
		_, got := runToolScenario(t, true, run)
		if len(got) != len(want) {
			t.Fatalf("%s: %d rows, want %d", name, len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: row %d differs\n got %.200q\nwant %.200q", name, i, got[i], want[i])
			}
		}
	}
}

// A call whose row text contains its whole output keeps one copy of it.
func TestSharedToolOutputKeepsOneCopy(t *testing.T) {
	h, _ := runToolScenario(t, true, func(h *History) {
		h.RecordToolLocked(false, "s", "a", true, "Terminal", "pending", []string{strings.Repeat("z", 4096)}, false)
		h.RecordToolLocked(false, "s", "a", false, "", "completed", []string{"done"}, false)
	})
	r := h.tools[h.saved]["a"]
	text := h.saved.Messages[r.index].Text
	start := uintptr(unsafe.Pointer(unsafe.StringData(text)))
	at := uintptr(unsafe.Pointer(unsafe.StringData(r.content[0])))
	if at < start || at+uintptr(len(r.content[0])) > start+uintptr(len(text)) {
		t.Fatal("the call's output prefix is a second copy of its row text")
	}
}
