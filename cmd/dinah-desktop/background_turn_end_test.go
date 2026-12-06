package main

import (
	"context"
	"sync"
	"testing"

	"studio/internal/sessionhost"
)

// observingConnection is a provider connection whose background read at turn end
// times out, and which records when its passive observation is switched on.
type observingConnection struct {
	*testProviderConnection
	mu       sync.Mutex
	observed []string
}

func (o *observingConnection) RefreshBackgroundWork(context.Context, string) error {
	return context.DeadlineExceeded
}
func (o *observingConnection) ObserveBackgroundWork(id string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.observed = append(o.observed, id)
}

// A background read that fails at turn end keeps the last task list. The poll that
// corrects it was switched on only by the bus's reconcile round, so with the bus
// closed a finished task stayed until the next turn. A failed read now switches the
// poll on itself.
func TestAFailedBackgroundReadAtTurnEndSwitchesOnThePoll(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	conn := &observingConnection{testProviderConnection: newTestProviderConnection()}
	release := s.WriteNativeAttachment()
	s.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: s.Provider(), NativeID: s.NativeID(), ProviderSessionID: s.ProviderSessionID(), Generation: 1, Connection: conn})
	release()
	a.turnSubagentsEnded(s)
	conn.mu.Lock()
	defer conn.mu.Unlock()
	if len(conn.observed) == 0 || conn.observed[0] != s.NativeID() {
		t.Fatalf("a failed read at turn end left the poll off: %v", conn.observed)
	}
}
