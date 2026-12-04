//go:build foundationfixtures

package foundation

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHandoffBriefAllocationIndependentOfGiantHistory(t *testing.T) {
	var baseline uint64
	for _, size := range []int64{1 << 20, 8 << 20, 32 << 20} {
		s, c := newTestStore(t)
		if _, err := s.AppendMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "task", Role: "you", Text: strings.NewReader("Continue the invented task with its existing constraints")}); err != nil {
			t.Fatal(err)
		}
		reader, _ := FixtureGiantText(size)
		if _, err := s.AppendMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "large", Role: "agent", Text: reader}); err != nil {
			t.Fatal(err)
		}
		// Warm only the same bounded queries before comparing allocation.
		if _, err := s.HandoffBrief(t.Context(), c.ID, 2, filepath.Join(t.TempDir(), "current.md")); err != nil {
			t.Fatal(err)
		}
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		brief, err := s.HandoffBrief(t.Context(), c.ID, 2, filepath.Join(t.TempDir(), "current.md"))
		if err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		allocated := after.TotalAlloc - before.TotalAlloc
		if handoffEncoded(brief) > HandoffBriefBytes {
			t.Fatal("encoded brief overflow")
		}
		if baseline == 0 {
			baseline = allocated
		} else if allocated > baseline+(256<<10) {
			t.Fatalf("brief allocation grew with history: baseline=%d current=%d", baseline, allocated)
		}
		if allocated > 4<<20 {
			t.Fatalf("brief allocated more than its bounded working ceiling: %d", allocated)
		}
		t.Logf("historyBytes=%d goAllocatedBytes=%d briefEncodedBytes=%d", size, allocated, handoffEncoded(brief))
	}
}
