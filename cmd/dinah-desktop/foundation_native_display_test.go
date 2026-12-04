package main

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"studio/internal/sessionhost"
)

func TestFoundationNativeCaptureDisplayIdentity(t *testing.T) {
	a, chat := presentationFixture(t)
	s := sessionhost.NewConversation(sessionhost.Identity{ID: chat.ID, NativeID: "invented-native", ProviderSessionID: "presentation-session", Provider: "codex", Cwd: chat.Workspace}, sessionhost.InitialActivity{Open: true}, false, true)
	capture := sessionhost.NewTranscriptCapture(&sync.Mutex{}, sessionhost.TranscriptCaptureHost{Foundation: &sessionhost.FoundationCapture{Store: a.foundation}, VisibleText: func(text string) string { return text }, RedactText: func(text string) string { return text }, Log: func(string, string, string, ...any) {}, Emit: func(string, any) {}})
	capture.Initialize(s, false)
	p := sessionhost.NewPrompt("Invented prompt", nil)
	s.StartTurn(&p)
	capture.RecordPrompt(s, &p)
	for _, part := range []struct{ mode, text string }{{"append", "**Invented "}, {"append", "summary**"}, {"snapshot", "**Invented summary** plus completion-only text"}} {
		raw, _ := json.Marshal(map[string]any{"sessionUpdate": "agent_thought_chunk", "turnId": "native-turn", "itemId": "item-one", "contentMode": part.mode, "content": map[string]string{"type": "text", "text": part.text}})
		capture.RecordUpdateLogged(s, raw, true)
	}
	page, err := a.ReadChatDisplay(chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Messages) != 2 {
		t.Fatalf("projected display rows = %d", len(page.Messages))
	}
	snapshot := page.Messages[1]
	if snapshot.TurnID == "" || snapshot.ItemID != "item-one" || snapshot.ContentMode != "snapshot" {
		t.Fatalf("native identity missing: %+v", snapshot)
	}
	if snapshot.Text != "**Invented summary** plus completion-only text" || !strings.Contains(snapshot.Text, "completion-only text") {
		t.Fatal("capture or display lost text")
	}
	raw, err := a.foundation.ReadMessages(t.Context(), chat.ID, 0, 64)
	if err != nil || len(raw.Messages) != 3 || raw.Messages[2].Kind != "correction" {
		t.Fatal("display mutated raw correction evidence", err)
	}
}
