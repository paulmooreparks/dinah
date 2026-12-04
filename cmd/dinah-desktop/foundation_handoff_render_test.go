package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"studio/internal/agents"
	"studio/internal/foundation"
)

type handoffBoundedSink struct {
	bytes.Buffer
	largest int
}

func (s *handoffBoundedSink) Write(p []byte) (int, error) {
	if len(p) > s.largest {
		s.largest = len(p)
	}
	return s.Buffer.Write(p)
}

func TestFoundationHandoffLongLinePaging(t *testing.T) {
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
	chat, err := store.CreateChat(ctx, foundation.Chat{ID: "wrapped-chat", Workspace: t.TempDir(), Title: "Invented long output"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(ctx, foundation.ProviderSession{ID: "wrapped-source", ChatID: chat.ID, Provider: "fixture", NativeID: "native-wrapped"}); err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("x", 5<<20) + "α😀終"
	key, err := store.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "wrapped-source", EventID: "long-tool", Role: "tool", Text: strings.NewReader(body)})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{foundation: store}
	var before, after bytes.Buffer
	if err = app.writeFoundationMarkdown(ctx, chat, &before); err != nil {
		t.Fatal(err)
	}
	var wrapped handoffBoundedSink
	if err = app.writeFoundationHandoff(ctx, chat, key.Seq, &wrapped); err != nil {
		t.Fatal(err)
	}
	if wrapped.largest > 32<<10 {
		t.Fatalf("destination write grew to %d", wrapped.largest)
	}
	if !bytes.HasPrefix(wrapped.Bytes(), []byte(handoffRenderingNote)) {
		t.Fatal("missing rendering explanation")
	}
	lines := bytes.SplitAfter(wrapped.Bytes(), []byte("\n"))
	for _, line := range lines {
		if len(line) > handoffLineBytes || !utf8.Valid(line) {
			t.Fatalf("invalid physical line of %d bytes", len(line))
		}
	}
	var paged strings.Builder
	for line := 1; line <= len(lines); line += 3 {
		limit := 3
		part, readErr := agents.ReadProviderTextRange(ctx, bytes.NewReader(wrapped.Bytes()), &line, &limit)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if len(part) > agents.MaxProviderText {
			t.Fatal("page exceeds response contract")
		}
		paged.WriteString(part)
	}
	if paged.String() != wrapped.String() {
		t.Fatal("paging lost or duplicated rendered bytes")
	}
	recovered := strings.TrimPrefix(paged.String(), handoffRenderingNote)
	recovered = strings.ReplaceAll(recovered, "\n"+handoffContinuation, "")
	if recovered != before.String() {
		t.Fatal("wrapped history cannot recover the complete shared rendering")
	}
	if err = app.writeFoundationMarkdown(ctx, chat, &after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before.Bytes(), after.Bytes()) || !bytes.Contains(after.Bytes(), []byte(body)) {
		t.Fatal("Save History changed")
	}
}

func TestFoundationHandoffUTF8WriteBoundaries(t *testing.T) {
	for _, source := range []string{strings.Repeat("a", handoffLineBytes-3) + "😀α終\r\nnext", strings.Repeat("😀", handoffLineBytes/2)} {
		var dst bytes.Buffer
		w := newHandoffLineWriter(&dst)
		for i := 0; i < len(source); i++ {
			if _, err := w.Write([]byte{source[i]}); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.finish(); err != nil {
			t.Fatal(err)
		}
		for _, line := range bytes.SplitAfter(dst.Bytes(), []byte("\n")) {
			if len(line) > handoffLineBytes || !utf8.Valid(line) {
				t.Fatal("UTF-8 or line bound violated")
			}
		}
		if strings.ReplaceAll(dst.String(), "\n"+handoffContinuation, "") != source {
			t.Fatal("split writes changed history bytes")
		}
	}
	w := newHandoffLineWriter(io.Discard)
	if _, err := w.Write([]byte{0xf0, 0x9f}); err != nil {
		t.Fatal(err)
	}
	if err := w.finish(); err == nil {
		t.Fatal("incomplete character accepted")
	}
}
