package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func runtimeTestApp(t *testing.T) *App {
	t.Helper()
	old := configOverride
	configOverride = t.TempDir()
	t.Cleanup(func() { configOverride = old })
	return &App{settings: Settings{BusSessions: map[string]string{}, RemovedChats: map[string]chatRemoval{}}}
}

func TestNativeRuntimePromptDoesNotWriteSettings(t *testing.T) {
	a := runtimeTestApp(t)
	path := filepath.Join(configDir(), "settings.json")
	original := []byte(`{"setupShown":true}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	s := newSessionState(&sessionSeed{ID: "invented-session", Provider: "devin", Cwd: t.TempDir()}, sessionInitial{})
	if err := a.beforeNativePrompt(s); err != nil {
		t.Fatal(err)
	}
	r, err := a.nativeRecord(s.ID())
	if err != nil || !r.LastFailed || !r.Prompted {
		t.Fatalf("missing conservative marker: %+v %v", r, err)
	}
	if err = a.afterNativePrompt(s, nil); err != nil {
		t.Fatal(err)
	}
	r, err = a.nativeRecord(s.ID())
	if err != nil || !r.Succeeded || r.LastFailed {
		t.Fatalf("missing completion: %+v %v", r, err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("settings changed: %s %v", got, err)
	}
	info, err := os.Stat(nativeRuntimePath("session", s.ID()))
	if err != nil || info.Size() > nativeRuntimeLimit {
		t.Fatalf("record size: %v %v", info, err)
	}
}

func TestNativeRuntimeFailedStartPreservesSettingsAndBlocks(t *testing.T) {
	a := runtimeTestApp(t)
	if err := os.WriteFile(filepath.Join(configDir(), "native-runtime"), []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	s := newSessionState(&sessionSeed{ID: "invented-failure", Provider: "devin"}, sessionInitial{})
	if err := a.beforeNativePrompt(s); err == nil {
		t.Fatal("failed persistence allowed dispatch")
	}
}

func TestNativeRuntimeStableRecipientAndConditionalRelease(t *testing.T) {
	a := runtimeTestApp(t)
	a.settings.BusSessions["old"] = "recipient"
	a.settings.BusSessions["new"] = "recipient"
	refusal := errors.New("already recovering")
	if _, err := a.reserveNativeAttempt("recipient", "old", refusal); err != nil {
		t.Fatal(err)
	}
	if _, err := a.reserveNativeAttempt("recipient", "new", refusal); !errors.Is(err, refusal) {
		t.Fatalf("second attempt: %v", err)
	}
	if err := a.releaseNativeAttempt("recipient", "new", "not-its-owner"); err != nil {
		t.Fatal(err)
	}
	s := newSessionState(&sessionSeed{ID: "new", Provider: "devin"}, sessionInitial{})
	if err := a.beforeNativePrompt(s); err != nil {
		t.Fatal(err)
	}
	if err := a.afterNativePrompt(s, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := a.reserveNativeAttempt("recipient", "new", refusal); err != nil {
		t.Fatalf("replacement completion did not release original fence: %v", err)
	}
}

func TestNativeRuntimeDeletionJoinsLateCompletion(t *testing.T) {
	a := runtimeTestApp(t)
	s := newSessionState(&sessionSeed{ID: "deleted", Provider: "devin"}, sessionInitial{})
	if err := a.beforeNativePrompt(s); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.settings.RemovedChats[s.ID()] = chatRemoval{Stage: "erasing", Recipient: "recipient"}
	a.mu.Unlock()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := a.afterNativePrompt(s, nil); err != nil {
			t.Error(err)
		}
	}()
	go func() {
		defer wg.Done()
		if err := a.eraseNativeRuntime([]string{s.ID()}, []string{"recipient"}); err != nil {
			t.Error(err)
		}
	}()
	wg.Wait()
	if _, err := os.Stat(nativeRuntimePath("session", s.ID())); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("completion recreated deleted record: %v", err)
	}
	if err := a.beforeNativePrompt(s); err == nil {
		t.Fatal("removed chat admitted prompt")
	}
}

func TestNativeRuntimeLegacyFallbackAndCorruption(t *testing.T) {
	a := runtimeTestApp(t)
	a.settings.NativeSessions = map[string]nativeSessionRecord{"legacy": {Prompted: true, LastFailed: true}}
	r, err := a.nativeRecord("legacy")
	if err != nil || !r.LastFailed {
		t.Fatalf("legacy state lost: %+v %v", r, err)
	}
	s := newSessionState(&sessionSeed{ID: "legacy", Provider: "devin"}, sessionInitial{})
	if err = a.beforeNativePrompt(s); err != nil {
		t.Fatal(err)
	}
	a.settings.NativeSessions = nil
	r, err = a.nativeRecord("legacy")
	if err != nil || !r.LastFailed {
		t.Fatalf("record did not survive legacy removal: %+v %v", r, err)
	}
	if err = os.WriteFile(nativeRuntimePath("session", "legacy"), bytes.Repeat([]byte("x"), nativeRuntimeLimit+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.nativeRecord("legacy"); err == nil {
		t.Fatal("oversized record accepted")
	}
}

func TestNativeRuntimeFailedWriteMakesZeroProviderCalls(t *testing.T) {
	a, conn := providerTestApp(t)
	s := newSessionState(&sessionSeed{ID: "codex:write-blocked", Provider: "codex", Cwd: t.TempDir()}, sessionInitial{Open: true})
	a.runtime.PutConversationLocked(s.ID(), s)
	a.transcriptCapture().Initialize(s, false)
	testAppletBridge(t, a, s.Cwd(), s.ID())
	failures := make(chan string, 1)
	a.sink = func(name string, data any) {
		if name == "agent:turn" {
			err, _ := data.(map[string]any)["error"].(string)
			failures <- err
		}
	}
	if err := os.WriteFile(filepath.Join(configDir(), "native-runtime"), []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.Send(s.ID(), "Invented prompt", nil, nil); err != nil {
		t.Fatal(err)
	}
	var failure string
	select {
	case failure = <-failures:
	case <-time.After(testWait):
		t.Fatal("failed write did not end turn")
	}
	if !a.turnIO().Close(testWait) {
		t.Fatal("failed write turn did not join")
	}
	if !strings.Contains(failure, "native-runtime") {
		t.Fatalf("failure did not reach durable pre-write: %s", failure)
	}
	for _, call := range conn.calls.Snapshot() {
		if call.method == "session/prompt" {
			t.Fatal("failed pre-write reached real provider dispatch")
		}
	}
}
