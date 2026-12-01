package main

import (
	"strings"
	"testing"
	"time"

	"studio/internal/sessionhost"
)

func TestDiagnosticHistoryGatherDoesNotWaitForRegistry(t *testing.T) {
	a := &App{}
	a.mu.Lock()
	defer a.mu.Unlock()
	done := make(chan sessionhost.HistoryResidencySnapshot, 1)
	go func() { done <- a.historyResidencyReport(64) }()
	select {
	case r := <-done:
		if r.State != "busy" || r.TotalChats != -1 || len(r.Chats) != 0 {
			t.Fatalf("busy registry result: %+v", r)
		}
	case <-time.After(time.Second):
		t.Fatal("diagnostics waited for the registry")
	}
}

func TestDiagnosticHistoryGatherCapsRegistryReferences(t *testing.T) {
	a := &App{}
	for i := 0; i < 20; i++ {
		c := sessionhost.NewConversation(sessionhost.Identity{ID: strings.Repeat("x", i+1), Provider: "test"}, sessionhost.InitialActivity{}, false, false)
		a.runtime.PutConversationLocked(c.ID(), c)
	}
	r := a.historyResidencyReport(3)
	if r.TotalChats != 20 || r.InspectedChats != 3 || r.State != "partial" {
		t.Fatalf("bounded gather: %+v", r)
	}
	for _, row := range r.Chats {
		if row.State != "unknown" {
			t.Fatalf("unbound history was inspected: %+v", row)
		}
	}
}
