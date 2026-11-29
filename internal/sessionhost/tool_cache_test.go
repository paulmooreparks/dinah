package sessionhost

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func TestToolCacheReleasesLargeBackingStrings(t *testing.T) {
	for _, snapshot := range []bool{false, true} {
		t.Run(fmt.Sprint(snapshot), func(t *testing.T) {
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			h := History{saved: &Transcript{}}
			for i := 0; i < 24; i++ {
				output := strings.Repeat("invented output ", 1<<16)
				id := fmt.Sprint(i)
				if snapshot {
					h.RecordSnapshotToolLocked(false, "chat", id, true, "Tool", "completed", []string{output}, false, func(s string) string { return s })
				} else {
					h.RecordToolLocked(false, "chat", id, true, "Tool", "completed", []string{output}, false)
				}
			}
			runtime.GC()
			runtime.ReadMemStats(&after)
			runtime.KeepAlive(&h)
			if growth := int64(after.HeapAlloc) - int64(before.HeapAlloc); growth > 8<<20 {
				t.Fatalf("completed tool cache retains %d bytes after GC", growth)
			}
		})
	}
}

func TestLegacyToolPrefixesPreserveRowsAndReplay(t *testing.T) {
	cut := func(s string) string {
		if len(s) > maxConversationToolText {
			return s[:maxConversationToolText] + fmt.Sprintf("\n[%d more characters of this result are in the chat's log]", len(s)-maxConversationToolText)
		}
		return s
	}
	for _, parts := range [][]string{nil, {""}, {"", ""}, {"small", ""}, {strings.Repeat("x", maxConversationToolText+500), "tail"}} {
		for _, replay := range []bool{false, true} {
			h := History{saved: &Transcript{}, replay: &Transcript{}}
			tr := h.saved
			if replay {
				tr = h.replay
			}
			h.RecordToolLocked(replay, "chat", "call", true, "Old", "pending", parts, false)
			added := []string{"", strings.Repeat("y", maxConversationToolText), "last"}
			h.RecordToolLocked(replay, "chat", "call", false, "New", "in_progress", added, false)
			all := append(append([]string{}, parts...), added...)
			want := cut(strings.Join(append([]string{"New", "Status: pending"}, all...), "\n"))
			if got := tr.Messages[0].Text; got != want {
				t.Fatalf("replay=%v first row differs: got length %d, want %d", replay, len(got), len(want))
			}
			end := strings.Repeat("z", maxConversationToolText+100)
			h.RecordToolLocked(replay, "chat", "call", false, "Final", "completed", []string{end}, false)
			want = cut(strings.Join(append([]string{"Final", "Status: pending"}, all...), "\n"))
			if len(tr.Messages) != 2 || tr.Messages[0].Text != want || tr.Messages[1].Text != cut("Status: completed\n"+end) {
				t.Fatal("terminal rows changed")
			}
		}
	}
}

func TestSnapshotPrefixReplacementKeepsTruncation(t *testing.T) {
	for _, replay := range []bool{false, true} {
		h := History{saved: &Transcript{}, replay: &Transcript{}}
		tr := h.saved
		if replay {
			tr = h.replay
		}
		identity := func(s string) string { return s }
		h.RecordSnapshotToolLocked(replay, "chat", "call", false, "Tool", "in_progress", []string{strings.Repeat("x", maxConversationToolText+300)}, false, identity)
		final := strings.Repeat("y", maxConversationToolText+700)
		h.RecordSnapshotToolLocked(replay, "chat", "call", true, "Final", "completed", []string{final}, false, identity)
		full := "Final\nStatus: completed\n" + final
		want := full[:maxConversationToolText] + fmt.Sprintf("\n[%d more characters of this result are in the chat's log]", len(full)-maxConversationToolText)
		if len(tr.Messages) != 1 || tr.Messages[0].Text != want {
			t.Fatal("authoritative snapshot changed the saved truncation")
		}
	}
}
