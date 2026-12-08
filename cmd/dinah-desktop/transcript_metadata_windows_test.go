package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"studio/internal/sessionhost"
)

func denySavedTranscriptBody(t *testing.T, path string) func() {
	t.Helper()
	wide, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(wide, windows.FILE_READ_DATA, windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		windows.CloseHandle(handle)
		t.Fatal(err)
	}
	if _, err := os.ReadFile(path); err == nil {
		windows.CloseHandle(handle)
		t.Fatal("fixture did not deny body reads")
	}
	return func() { windows.CloseHandle(handle) }
}

func TestSavedMessageCountReusesCommittedMetadata(t *testing.T) {
	a := onComputer(t, t.TempDir())
	tr := &sessionhost.Transcript{SessionID: "metadata-count", Provider: "codex", Messages: []ConversationMessage{{Role: "you", Text: "Question"}, {Role: "agent", Text: "Answer"}, {Role: "tool", Text: strings.Repeat("example", 1<<18)}}}
	if err := writeTranscript(tr); err != nil {
		t.Fatal(err)
	}
	close := denySavedTranscriptBody(t, transcriptPath(tr.SessionID))
	defer close()
	if count, known := a.savedMessageCount(tr.SessionID); !known || count != 2 {
		t.Fatalf("count reread the body: %d %v", count, known)
	}
}

func TestWaitingRouteUsesLiveWorkspace(t *testing.T) {
	a, _ := providerTestApp(t)
	id := "codex:metadata-live"
	live, saved := t.TempDir(), t.TempDir()
	s := newSessionState(&sessionSeed{ID: id, Provider: "codex", Cwd: live}, sessionInitial{Open: true})
	a.runtime.PutConversationLocked(id, s)
	a.settings.SessionProviders = map[string]string{id: "codex"}
	if err := writeTranscript(&sessionhost.Transcript{SessionID: id, Provider: "codex", Workspace: saved, Complete: true}); err != nil {
		t.Fatal(err)
	}
	route, err := a.waitingRoute(id, t.TempDir())
	if err != nil || route.Cwd != live {
		t.Fatalf("live workspace: %+v %v", route, err)
	}
}

func TestWaitingRouteValidatesClosedWorkspace(t *testing.T) {
	a, _ := providerTestApp(t)
	id := "codex:metadata-closed"
	saved, fallback := t.TempDir(), t.TempDir()
	a.settings.SessionProviders = map[string]string{id: "codex"}
	a.runtime.PutConversationLocked(id, newSessionState(&sessionSeed{ID: id, Provider: "codex", Cwd: t.TempDir()}, sessionInitial{Open: false}))
	if err := writeTranscript(&sessionhost.Transcript{SessionID: id, Provider: "codex", Workspace: saved, Complete: true}); err != nil {
		t.Fatal(err)
	}
	route, err := a.waitingRoute(id, fallback)
	if err != nil || route.Cwd != saved {
		t.Fatalf("closed workspace: %+v %v", route, err)
	}
	if err := os.WriteFile(transcriptPath(id), []byte(`{"workspace":"not a validated transcript"}`), 0600); err != nil {
		t.Fatal(err)
	}
	route, err = a.waitingRoute(id, fallback)
	if err != nil || route.Cwd != fallback {
		t.Fatalf("corrupt closed workspace: %+v %v", route, err)
	}
}

func TestSavedMessageCountRefreshesAfterOwnWriteAndExternalReplacement(t *testing.T) {
	a := onComputer(t, t.TempDir())
	tr := &sessionhost.Transcript{SessionID: "count-progress", Messages: []ConversationMessage{{Role: "agent", Text: "first"}}}
	if err := writeTranscript(tr); err != nil {
		t.Fatal(err)
	}
	if n, ok := a.savedMessageCount(tr.SessionID); !ok || n != 1 {
		t.Fatal(n, ok)
	}
	tr.Messages = append(tr.Messages, ConversationMessage{Role: "you", Text: "next"})
	if err := writeTranscript(tr); err != nil {
		t.Fatal(err)
	}
	close := denySavedTranscriptBody(t, transcriptPath(tr.SessionID))
	n, ok := a.savedMessageCount(tr.SessionID)
	close()
	if !ok || n != 2 {
		t.Fatal(n, ok)
	}
	tr.Deleted = true
	if err := writeTranscript(tr); err != nil {
		t.Fatal(err)
	}
	if n, ok := a.savedMessageCount(tr.SessionID); ok || n != 0 {
		t.Fatal("deleted count", n, ok)
	}
	tr.Deleted = false
	tr.Messages = append(tr.Messages, ConversationMessage{Role: "agent", Text: "external"})
	data, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(transcriptPath(tr.SessionID), data, 0600); err != nil {
		t.Fatal(err)
	}
	if n, ok := a.savedMessageCount(tr.SessionID); !ok || n != 3 {
		t.Fatal("external count", n, ok)
	}
}
