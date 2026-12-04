package foundation

import (
	"testing"
	"time"
)

func TestRecycleRetirementRouteDistinguishesActiveDormantAndFinal(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	now := time.Now().UTC()
	entries := make([]RecycleEntry, 3)
	stage := func(index int) {
		t.Helper()
		var err error
		entries[index], err = s.BeginRecycle(t.Context(), chats[index].ID, 1, now)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.AdvanceRecycle(t.Context(), chats[index].ID, entries[index].Token, "retaining", "retained", now); err != nil {
			t.Fatal(err)
		}
	}
	check := func(successor string, dormant bool) {
		t.Helper()
		route, err := s.RecycleFinalRoute(t.Context(), chats[2].ID, entries[2].Token)
		if err != nil || !route.Owns || route.Recipient != chats[0].ID || route.Successor != successor || route.Dormant != dormant {
			t.Fatal(route, err)
		}
	}
	stage(2)
	check(chats[1].ID, false)
	stage(1)
	check(chats[0].ID, true)
	if route, err := s.RecycleFinalRoute(t.Context(), chats[1].ID, entries[1].Token); err != nil || route.Owns {
		t.Fatal("historical source acquired recipient mutation", route, err)
	}
	stage(0)
	check("", true)
	for _, index := range []int{0, 1} {
		entry := entries[index]
		if err := s.BeginRecycleFinalization(t.Context(), entry.ChatID, entry.Token, RecycleDeleteNow, now); err != nil {
			t.Fatal(err)
		}
		recordInventedNativeResults(t, s, entry)
		finishRecycleMetadata(t, s, entry)
	}
	check("", false)
}
