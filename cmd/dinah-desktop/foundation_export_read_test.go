package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"studio/internal/acp"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func TestFoundationExportReadProtocolBoundary(t *testing.T) {
	a, conn := providerTestApp(t)
	ctx := context.Background()
	root := filepath.Join(configDir(), "invented-foundation")
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a.foundation = store
	chat, err := store.CreateChat(ctx, foundation.Chat{ID: "export-reader", Workspace: t.TempDir(), Title: "Invented export"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(ctx, foundation.ProviderSession{ID: "source", ChatID: chat.ID, Provider: "codex", NativeID: "source-native"}); err != nil {
		t.Fatal(err)
	}
	chat, err = store.Chat(ctx, chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "source", EventID: "first", Role: "you", Text: strings.NewReader("Invented captured history")}); err != nil {
		t.Fatal(err)
	}
	s := newSessionState(&sessionSeed{ID: chat.ID, Provider: "codex", Cwd: chat.Workspace}, sessionInitial{Open: true})
	a.runtime.PutConversationLocked(s.ID(), s)
	targetID := "target"
	host := foundation.SwitchHost{
		EndTurn:     func(context.Context, foundation.Chat, bool) (func(), error) { return func() {}, nil },
		WriteExport: a.writeFoundationHandoff,
		Allocate: func(context.Context, foundation.SwitchTarget) (foundation.ProviderSession, error) {
			return foundation.ProviderSession{ID: targetID, ChatID: chat.ID, Provider: "codex", NativeID: targetID + "-native"}, nil
		},
		Activated: func(current foundation.SwitchAttachment) {
			release := s.WriteNativeAttachment()
			s.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: "codex", NativeID: current.Session.NativeID, ProviderSessionID: current.Session.ID, Generation: current.Chat.Generation, Connection: conn})
			release()
		},
		Send: func(context.Context, foundation.SwitchDelivery) (foundation.SwitchSendStatus, error) {
			return foundation.SwitchSendAccepted, nil
		},
	}
	result, err := store.Switch(ctx, foundation.SwitchRequest{ChatID: chat.ID, Provider: "codex", ExpectedGeneration: chat.Generation}, host)
	if err != nil {
		t.Fatal(err)
	}
	h := a.newAgentHandler()
	h.BindConnection(conn)
	read := func(native, path string) (any, *acp.Error) {
		p, _ := json.Marshal(acp.ReadTextFileParams{SessionID: native, Path: path})
		return h.Request(ctx, "fs/read_text_file", p)
	}
	value, rpcErr := read("target-native", result.ExportPath)
	if rpcErr != nil || !strings.Contains(value.(acp.ReadTextFileResult).Content, "Invented captured history") {
		t.Fatal("current export read denied", rpcErr)
	}
	neighbor := filepath.Join(root, "history-exports", "uncommitted.md")
	if err = os.WriteFile(neighbor, []byte("uncommitted"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{neighbor, filepath.Join(root, "foundation.db"), filepath.Join(root, "history-exports", "..", "foundation.db")} {
		if _, rpcErr = read("target-native", path); rpcErr == nil {
			t.Fatal("protected neighboring file read", path)
		}
	}
	if _, rpcErr = read("source-native", result.ExportPath); rpcErr == nil {
		t.Fatal("old session read accepted")
	}
	p, _ := json.Marshal(acp.WriteTextFileParams{SessionID: "target-native", Path: result.ExportPath, Content: "overwrite"})
	if _, rpcErr = h.Request(ctx, "fs/write_text_file", p); rpcErr == nil {
		t.Fatal("read grant allowed write")
	}
	targetID = "next-target"
	next, err := store.Switch(ctx, foundation.SwitchRequest{ChatID: chat.ID, Provider: "codex", ExpectedGeneration: result.Attachment.Chat.Generation}, host)
	if err != nil {
		t.Fatal(err)
	}
	if _, rpcErr = read("next-target-native", result.ExportPath); rpcErr == nil {
		t.Fatal("old export grant survived session change")
	}
	if _, rpcErr = read("next-target-native", next.ExportPath); rpcErr != nil {
		t.Fatal("new committed export denied", rpcErr)
	}
	if err = store.DeleteChat(ctx, chat.ID, next.Attachment.Chat.Generation); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr = read("next-target-native", next.ExportPath); rpcErr == nil {
		t.Fatal("deleted export remained readable")
	}
}
