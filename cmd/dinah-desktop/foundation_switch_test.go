package main

import (
	"context"
	"io"
	"strings"
	"testing"

	"studio/internal/foundation"
)

type foundationFenceSink struct {
	body   strings.Builder
	append func()
	once   bool
}

func (s *foundationFenceSink) Write(data []byte) (int, error) {
	if !s.once {
		s.once = true
		s.append()
	}
	return s.body.Write(data)
}

func TestFoundationSwitchExportHonorsSequenceFence(t *testing.T) {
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
	chat, err := store.CreateChat(ctx, foundation.Chat{ID: "stable-export-chat", Workspace: t.TempDir(), Title: "Invented switch"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(ctx, foundation.ProviderSession{ID: "source-attachment", ChatID: chat.ID, Provider: "fixture", NativeID: "native-source"}); err != nil {
		t.Fatal(err)
	}
	appendMessage := func(event, text string) foundation.MessageKey {
		t.Helper()
		key, err := store.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "source-attachment", EventID: event, Role: "you", Text: strings.NewReader(text), Content: map[string]io.Reader{"structured_metadata": strings.NewReader("invented metadata " + event)}})
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	fence := appendMessage("included", "Complete captured source text α😀")
	appendMessage("later-before-export", "Excluded later text")
	sink := &foundationFenceSink{append: func() { appendMessage("later-during-export", "Excluded during sink callback") }}
	app := &App{foundation: store}
	if err = app.writeFoundationMarkdownThrough(ctx, chat, fence.Seq, sink); err != nil {
		t.Fatal(err)
	}
	body := sink.body.String()
	if !strings.Contains(body, "Complete captured source text α😀") || !strings.Contains(body, "invented metadata included") || strings.Contains(body, "Excluded") || strings.Contains(body, "invented metadata later") {
		t.Fatal("export crossed its sequence fence or lost included text")
	}
	partial, _, err := store.StartMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "source-attachment", EventID: "interrupted-prefix", Role: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AppendToMessage(ctx, partial, "text", strings.NewReader("Captured interrupted prefix")); err != nil {
		t.Fatal(err)
	}
	var interrupted strings.Builder
	if err = app.writeFoundationMarkdownThrough(ctx, chat, partial.Seq, &interrupted); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(interrupted.String(), "[Interrupted message: only the captured prefix is available.]") || !strings.Contains(interrupted.String(), "Captured interrupted prefix") {
		t.Fatal("interrupted prefix was lost or represented as complete")
	}
	page, err := store.ReadMessages(ctx, chat.ID, 0, 64)
	if err != nil {
		t.Fatal(err)
	}
	if page.Messages[len(page.Messages)-1].Complete {
		t.Fatal("export completed the interrupted stored row")
	}
	if err = app.writeFoundationMarkdownThrough(ctx, chat, -1, io.Discard); err == nil {
		t.Fatal("negative sequence fence accepted")
	}
}
