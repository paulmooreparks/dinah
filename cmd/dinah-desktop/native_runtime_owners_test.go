package main

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestNativeRuntimeOwnerLimitWaitsForSlotAndCancellation(t *testing.T) {
	a := runtimeTestApp(t)
	holders := make([]*nativeRuntimeLease, nativeRuntimeOwnerLimit)
	for i := range holders {
		var err error
		holders[i], err = a.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{"session", fmt.Sprint(i)})
		if err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		for _, h := range holders {
			if h != nil {
				h.release()
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if lease, err := a.nativeRuntime.acquire(ctx, nativeRuntimeKey{"session", "257"}); !errors.Is(err, context.DeadlineExceeded) {
		if lease != nil {
			lease.release()
		}
		t.Fatalf("full owner map did not wait on context: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		h, err := a.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{"session", "257"})
		if h != nil {
			h.release()
		}
		done <- err
	}()
	holders[0].release()
	holders[0] = nil
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("waiter did not obtain released slot")
	}
	for i, h := range holders {
		if h != nil {
			h.release()
			holders[i] = nil
		}
	}
	a.nativeRuntime.mu.Lock()
	n := len(a.nativeRuntime.entries)
	a.nativeRuntime.mu.Unlock()
	if n != 0 {
		t.Fatalf("idle owner entries retained: %d", n)
	}
}

func TestNativeRuntimeNewerRecoveryOwnerSurvivesCompletion(t *testing.T) {
	a := runtimeTestApp(t)
	a.settings.BusSessions["replacement"] = "recipient"
	refusal := errors.New("already recovering")
	oldToken, err := a.reserveNativeAttempt("recipient", "old", refusal)
	if err != nil {
		t.Fatal(err)
	}
	s := newSessionState(&sessionSeed{ID: "replacement", Provider: "devin"}, sessionInitial{})
	if err := a.beforeNativePrompt(s); err != nil {
		t.Fatal(err)
	}
	if err := a.releaseNativeAttempt("recipient", "old", oldToken); err != nil {
		t.Fatal(err)
	}
	newToken, err := a.reserveNativeAttempt("recipient", "newer", refusal)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.afterNativePrompt(s, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := a.reserveNativeAttempt("recipient", "other", refusal); !errors.Is(err, refusal) {
		t.Fatalf("stale completion cleared newer attempt: %v", err)
	}
	if err := a.releaseNativeAttempt("recipient", "newer", newToken); err != nil {
		t.Fatal(err)
	}
}

func TestNativeRuntimeRestartErasingDeletesBothRecordKinds(t *testing.T) {
	a := runtimeTestApp(t)
	a.settings.BusSessions["deleted"] = "recipient"
	if _, err := a.reserveNativeAttempt("recipient", "deleted", errors.New("already recovering")); err != nil {
		t.Fatal(err)
	}
	s := newSessionState(&sessionSeed{ID: "deleted", Provider: "devin"}, sessionInitial{})
	if err := a.beforeNativePrompt(s); err != nil {
		t.Fatal(err)
	}
	a.settings.RemovedChats["deleted"] = chatRemoval{Group: "group", Stage: "erasing", Recipient: "recipient"}
	delete(a.settings.BusSessions, "deleted")
	if err := saveSettings(a.settings); err != nil {
		t.Fatal(err)
	}
	saved, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	restarted := &App{settings: saved}
	if err = restarted.finishErasingChat("group"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ kind, id string }{{"session", "deleted"}, {"recipient", "recipient"}} {
		lease, err := restarted.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{item.kind, item.id})
		if err != nil {
			t.Fatal(err)
		}
		_, found, readErr := readNativeRuntime(lease.file(item.kind, item.id), item.id)
		lease.release()
		if readErr != nil || found {
			t.Fatalf("record survived restart erasure: %+v %v", item, readErr)
		}
	}
}

func TestNativeRuntimeSameSourceRetryKeepsNewOwner(t *testing.T) {
	a := runtimeTestApp(t)
	a.settings.BusSessions["replacement"] = "recipient"
	refusal := errors.New("already recovering")
	old, err := a.reserveNativeAttempt("recipient", "source", refusal)
	if err != nil {
		t.Fatal(err)
	}
	s := newSessionState(&sessionSeed{ID: "replacement", Provider: "devin"}, sessionInitial{})
	if err = a.beforeNativePrompt(s); err != nil {
		t.Fatal(err)
	}
	if err = a.releaseNativeAttempt("recipient", "source", old); err != nil {
		t.Fatal(err)
	}
	newer, err := a.reserveNativeAttempt("recipient", "source", refusal)
	if err != nil {
		t.Fatal(err)
	}
	if newer == old {
		t.Fatal("retry reused recovery owner")
	}
	if err = a.afterNativePrompt(s, nil); err != nil {
		t.Fatal(err)
	}
	if err = a.releaseNativeAttempt("recipient", "source", old); err != nil {
		t.Fatal(err)
	}
	if _, err = a.reserveNativeAttempt("recipient", "other", refusal); !errors.Is(err, refusal) {
		t.Fatalf("stale completion or release erased newer retry: %v", err)
	}
	if err = a.releaseNativeAttempt("recipient", "source", newer); err != nil {
		t.Fatal(err)
	}
}
