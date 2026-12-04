package foundation

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestHistoryProjectionScopeAuthorizesFenceAndExpires(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	if err := s.DeleteChat(t.Context(), chats[0].ID, 1); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var escaped context.Context
	err := s.WithHistorySegmentRead(ctx, chats[2].ID, chats[0].ID, 1, func(ctx context.Context) error {
		escaped = ctx
		// Nested scalar reads reuse the scope instead of recursively locking.
		part, err := s.ReadHistoryTextAtFence(ctx, chats[2].ID, MessageKey{ChatID: chats[0].ID, Seq: 1}, 1, "text", 0)
		if err != nil || part.Text == "" {
			t.Fatal(part, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	called := false
	read := func(context.Context) error { called = true; return nil }
	if err = s.WithHistorySegmentRead(ctx, chats[2].ID, chats[0].ID, 2, read); !errors.Is(err, ErrHandoffDenied) || called {
		t.Fatal("widened fence reached projection", err, called)
	}
	if err = s.WithHistorySegmentRead(escaped, chats[2].ID, chats[0].ID, 1, read); !errors.Is(err, ErrInvalid) || called {
		t.Fatal("expired scope reached projection", err, called)
	}
	last, err := s.Session(ctx, chats[2].ActiveSessionID)
	if err != nil {
		t.Fatal(err)
	}
	key, err := s.AppendMessage(ctx, MessageInput{ChatID: chats[2].ID, SessionID: last.ID, EventID: "later", Role: "you"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.WithHistorySegmentRead(ctx, chats[2].ID, chats[2].ID, 1, func(ctx context.Context) error {
		if err := s.AuthorizeHistoryMessageAtFence(ctx, chats[2].ID, key, 2); !errors.Is(err, ErrHandoffDenied) {
			t.Fatal("nested projection widened its live ceiling", err)
		}
		if err := s.StreamHistory(ctx, chats[2].ID, 0, func(HistorySegment, *HistoryMessageReader) error { return nil }); !errors.Is(err, ErrHandoffDenied) {
			t.Fatal("segment scope widened into a full export", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
