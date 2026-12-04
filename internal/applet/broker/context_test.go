package broker

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/applet"
)

func TestStartIDContextRetainsAuthorizationUntilRevocation(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	b := &Broker{State: t.TempDir(), Registry: testRegistry(t, &calls, release)}
	type ownerKey struct{}
	parent, cancel := context.WithCancel(context.WithValue(context.Background(), ownerKey{}, "immutable-owner"))
	defer cancel()
	entered := make(chan struct{})
	b.Consent = func(ctx context.Context, _ Invocation, _ applet.Action) error {
		if ctx.Value(ownerKey{}) != "immutable-owner" {
			t.Error("authorization context was lost")
		}
		close(entered)
		<-ctx.Done()
		return ctx.Err()
	}
	v, err := b.StartIDContext(parent, t.TempDir(), "chat", "owner", "abcdef0123456789", pureRef, `{}`, "", time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	<-entered
	if calls.Load() != 0 {
		t.Fatal("handler ran before consent")
	}
	cancel()
	waitFor(t, b, v.Workspace, v.OwnerID, v.ID, "cancelled")
	if calls.Load() != 0 {
		t.Fatal("revoked queued consent ran the handler")
	}
}

func TestCancelActionOwnerLeavesUnrelatedAppletAlive(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	b := &Broker{State: t.TempDir(), Registry: testRegistry(t, &calls, release)}
	ws := t.TempDir()
	first, err := b.StartID(ws, "chat", "owner", "aaaaaaaaaaaaaaaa", pureRef, `{}`, "", time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.StartID(ws, "chat", "owner", "bbbbbbbbbbbbbbbb", onceRef, `{}`, "", time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	b.CancelActionOwner(ws, "chat", "owner", pureRef)
	waitFor(t, b, ws, "owner", first.ID, "cancelled")
	v, err := b.Get(ws, "chat", "owner", second.ID)
	if err != nil || v.Status != "running" {
		t.Fatal("unrelated applet was cancelled", err)
	}
	close(release)
	waitFor(t, b, ws, "owner", second.ID, "done")
}
