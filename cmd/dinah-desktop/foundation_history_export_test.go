package main

import (
	"context"
	"io"
	"strings"
	"testing"

	"studio/internal/foundation"
)

func TestFoundationInheritedMarkdownUsesHiddenOriginalRows(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	stop, err := store.StartDisplayProjection(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	info, err := a.CreateNamedChat(t.TempDir(), "codex", "", "Invented source export")
	if err != nil {
		t.Fatal(err)
	}
	source := a.session(info.ID)
	if _, err = store.AppendMessage(t.Context(), foundation.MessageInput{ChatID: info.ID, SessionID: source.ProviderSessionID(), EventID: "original", Role: "agent", Text: strings.NewReader("Invented original reply"), Content: map[string]io.Reader{"tool_output": strings.NewReader("Invented original tool output")}}); err != nil {
		t.Fatal(err)
	}
	var host foundation.SwitchHost
	host.EndTurn = func(context.Context, foundation.Chat, bool) (func(), error) { return func() {}, nil }
	host.WriteExport = a.writeFoundationHandoff
	host.Allocate = func(_ context.Context, target foundation.SwitchTarget) (foundation.ProviderSession, error) {
		return foundation.ProviderSession{ID: foundation.NewID(), ChatID: target.Chat.ID, Provider: target.Provider, NativeID: "invented-export-native"}, nil
	}
	host.Activated = func(foundation.SwitchAttachment) {}
	host.Send = func(context.Context, foundation.SwitchDelivery) (foundation.SwitchSendStatus, error) {
		return foundation.SwitchSendAccepted, nil
	}
	chat, err := store.Chat(t.Context(), info.ID)
	if err != nil {
		t.Fatal(err)
	}
	next, err := store.ContinueWorkspace(t.Context(), foundation.WorkspaceContinuationRequest{ChatID: info.ID, Workspace: t.TempDir(), ExpectedGeneration: chat.Generation, ExpectedThrough: 1}, host)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.DeleteChat(t.Context(), info.ID, chat.Generation); err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	if err = a.writeFoundationInheritedMarkdownThrough(t.Context(), next.Attachment.Chat, 0, &text); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "Invented original reply") || !strings.Contains(text.String(), "### tool_output\n\nInvented original tool output") || !strings.Contains(text.String(), "## Codex") {
		t.Fatal(text.String())
	}
	page, err := a.ReadChatDisplay(next.Attachment.Chat.ID)
	if err != nil || len(page.Messages) != 1 || page.Messages[0].Text != "Invented original reply" || page.Messages[0].Provider != "codex" {
		t.Fatal("hidden ancestor display", page, err)
	}
	var saved strings.Builder
	if err = a.writeFoundationMarkdownThrough(t.Context(), next.Attachment.Chat, 0, &saved); err != nil || saved.String() != text.String() {
		t.Fatal("Save History diverged from inherited renderer", err)
	}
}
