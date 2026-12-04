package foundation

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHistoryStreamRetainsDeletedAncestorsAndExpiresReaders(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	for _, chat := range chats[:2] {
		if err := s.DeleteChat(t.Context(), chat.ID, 1); err != nil {
			t.Fatal(err)
		}
	}
	var text strings.Builder
	var escaped *HistoryMessageReader
	var keys []MessageKey
	err := s.StreamHistory(t.Context(), chats[2].ID, 0, func(_ HistorySegment, r *HistoryMessageReader) error {
		keys = append(keys, r.Message.MessageKey)
		escaped = r
		// Presentation metadata cannot redirect the reader's private original key.
		r.Message.ChatID = "unrelated"
		return r.WriteText("text", &text)
	})
	if err != nil || len(keys) != 3 || keys[0].ChatID != chats[0].ID || keys[2].ChatID != chats[2].ID || !strings.Contains(text.String(), "Opening task") {
		t.Fatal(keys, text.String(), err)
	}
	if err = escaped.WriteText("text", io.Discard); !errors.Is(err, ErrInvalid) {
		t.Fatal("escaped reader remained valid", err)
	}
	brief, err := s.HandoffBrief(t.Context(), chats[2].ID, 1, s.root+string(os.PathSeparator)+"invented-export.md")
	if err != nil || !strings.Contains(brief, "Opening task") || !strings.Contains(brief, "Invented inherited segment") || handoffEncoded(brief) > HandoffBriefBytes {
		t.Fatal(brief, err)
	}
}

func TestWorkspaceExportReusesSerializedScopeAndRejectsEscapedContext(t *testing.T) {
	s, chats, host, _ := historyChainFixture(t)
	for _, chat := range chats[:2] {
		if err := s.DeleteChat(t.Context(), chat.ID, 1); err != nil {
			t.Fatal(err)
		}
	}
	var escaped context.Context
	host.WriteExport = func(ctx context.Context, chat Chat, fence int64, w io.Writer) error {
		escaped = ctx
		return s.StreamHistory(ctx, chat.ID, fence, func(_ HistorySegment, r *HistoryMessageReader) error { return r.WriteText("text", w) })
	}
	originalSend := host.Send
	host.Send = func(ctx context.Context, d SwitchDelivery) (SwitchSendStatus, error) {
		if ctx.Value(historyScopeKey{}) != nil {
			t.Fatal("synchronous history scope leaked into dispatch")
		}
		return originalSend(ctx, d)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result, err := s.Switch(ctx, SwitchRequest{ChatID: chats[2].ID, Provider: "fixture", ExpectedGeneration: 1}, host)
	if err != nil {
		t.Fatal(err)
	}
	bytes, err := os.ReadFile(result.ExportPath)
	if err != nil || !strings.Contains(string(bytes), "Opening task") || strings.Count(string(bytes), "Invented inherited segment") != 2 {
		t.Fatal(string(bytes), err)
	}
	if err = s.StreamHistory(escaped, chats[2].ID, 0, func(HistorySegment, *HistoryMessageReader) error { return nil }); !errors.Is(err, ErrInvalid) {
		t.Fatal("escaped serialized scope remained valid", err)
	}
}

func TestHistoryResolverRejectsCyclesForDisplayExportAndRouting(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	if _, err := s.db.Exec("UPDATE workspace_continuations SET source=? WHERE source=?", chats[2].ID, chats[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.HistorySegments(t.Context(), chats[2].ID, 0); err == nil {
		t.Fatal("cyclic ancestry accepted")
	}
	if _, err := s.RecipientHead(t.Context(), chats[0].ID); err == nil {
		t.Fatal("cyclic route accepted")
	}
	if err := s.StreamHistory(t.Context(), chats[2].ID, 0, func(HistorySegment, *HistoryMessageReader) error { return nil }); err == nil {
		t.Fatal("cyclic export accepted")
	}
}

func TestWorkspaceContinuationDepthIsExplicitAndBounded(t *testing.T) {
	s, source, host, _, _ := workspaceFixture(t)
	host.Allocate = func(_ context.Context, target SwitchTarget) (ProviderSession, error) {
		return ProviderSession{ID: NewID(), ChatID: target.Chat.ID, Provider: target.Provider, NativeID: NewID()}, nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for depth := 1; depth < 100; depth++ {
		fence := int64(0)
		if depth == 1 {
			fence = 1
		}
		result, err := s.ContinueWorkspace(ctx, WorkspaceContinuationRequest{ChatID: source.ID, Workspace: t.TempDir(), ExpectedGeneration: 1, ExpectedThrough: fence}, host)
		if err != nil {
			t.Fatal(depth, err)
		}
		source = result.Attachment.Chat
	}
	segments, err := s.HistorySegments(ctx, source.ID, 0)
	if err != nil || len(segments) != 100 {
		t.Fatal(len(segments), err)
	}
	host.Allocate = func(context.Context, SwitchTarget) (ProviderSession, error) {
		t.Fatal("depth overflow reached provider allocation")
		return ProviderSession{}, nil
	}
	if _, err = s.ContinueWorkspace(ctx, WorkspaceContinuationRequest{ChatID: source.ID, Workspace: t.TempDir(), ExpectedGeneration: 1}, host); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}
