package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
	"testing"
)

func TestFoundationStreamingExportUsesSharedMarkdown(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	chat, err := store.CreateChat(ctx, foundation.Chat{ID: "export", Workspace: t.TempDir(), Title: "Invented title"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(ctx, foundation.ProviderSession{ID: "export-session", ChatID: chat.ID, Provider: "fixture", NativeID: "different-native"}); err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("Unicode α😀\n", 120000)
	if _, err = store.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "export-session", EventID: "complete", Role: "you", Text: strings.NewReader(body)}); err != nil {
		t.Fatal(err)
	}
	app := &App{foundation: store}
	var got, want bytes.Buffer
	if err = app.writeFoundationMarkdown(ctx, chat, &got); err != nil {
		t.Fatal(err)
	}
	if err = sessionhost.RenderHistoryMarkdown(&want, chat.Title, "", []sessionhost.ConversationMessage{{Role: "you", Text: body}}, providerName); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Fatal("streamed Markdown differs from the shared renderer")
	}
	typed := strings.Repeat("tool-result\n", 120000)
	if _, err = store.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "export-session", EventID: "typed", Role: "tool", Text: strings.NewReader("A tool result"), Content: map[string]io.Reader{"tool_output": strings.NewReader(typed)}}); err != nil {
		t.Fatal(err)
	}
	got.Reset()
	if err = app.writeFoundationMarkdown(ctx, chat, &got); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.String(), typed) {
		t.Fatal("typed tool output absent from complete export")
	}
}
