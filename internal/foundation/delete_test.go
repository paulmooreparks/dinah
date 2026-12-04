package foundation

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeleteGenerationAndRestartExclusion(t *testing.T) {
	s, c, host, _ := switchFixture(t)
	ctx := t.Context()
	if err := s.DeleteChat(ctx, c.ID, c.Generation+1); !errors.Is(err, ErrSwitchChanged) {
		t.Fatal(err)
	}
	if _, err := s.Chat(ctx, c.ID); err != nil {
		t.Fatal("stale request changed source", err)
	}
	key, _, err := s.StartMessage(ctx, MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "giant", Role: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AppendToMessage(ctx, key, "text", io.LimitReader(repeatDeletionByte{}, 33*ChunkBytes)); err != nil {
		t.Fatal(err)
	}
	if err = s.beginChatDelete(ctx, c.ID, c.Generation); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteChat(ctx, c.ID, c.Generation+1); !errors.Is(err, ErrSwitchChanged) {
		t.Fatal("stale retry mutated deletion", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err = s.DeleteChat(cancelled, c.ID, c.Generation); !errors.Is(err, context.Canceled) {
		t.Fatal("cancel after exclusion did not preserve retry", err)
	}
	// Derived display phases precede raw text. Keep testing the text phase's
	// original 16-chunk bound rather than assuming it is phase zero.
	n, err := s.deleteChatBatch(ctx, c.ID, c.Generation, len(displayDeleteStatements))
	if err != nil || n != 16 {
		t.Fatal("batch exceeded chunk bound", n, err)
	}
	var left int
	if err = s.db.QueryRow("SELECT count(*) FROM message_text WHERE chat_id=?", c.ID).Scan(&left); err != nil || left != 18 {
		t.Fatal(left, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, s.root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	checks := []struct {
		name string
		run  func() error
	}{
		{"chat", func() error { _, e := s.Chat(ctx, c.ID); return e }},
		{"session", func() error { _, e := s.Session(ctx, "session-one"); return e }},
		{"messages", func() error { _, e := s.ReadMessages(ctx, c.ID, 0, 32); return e }},
		{"text", func() error { _, e := s.ReadText(ctx, key, "text", 0); return e }},
		{"prompts", func() error { _, e := s.ReadPrompts(ctx, c.ID, 0, false); return e }},
		{"write", func() error { return s.WriteText(ctx, key, "text", io.Discard) }},
		{"walk", func() error {
			return s.WalkMessages(ctx, c.ID, 0, func(Message) error { t.Error("visited deleting history"); return nil })
		}},
		{"append", func() error {
			_, e := s.AppendMessage(ctx, MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "late", Role: "you"})
			return e
		}},
		{"chunk", func() error { return s.AppendToMessage(ctx, key, "text", strings.NewReader("late")) }},
		{"complete", func() error { return s.CompleteMessage(ctx, key) }},
		{"picture", func() error { _, e := s.AddPicture(ctx, key, "image/png", strings.NewReader("late")); return e }},
		{"title", func() error { return s.SetTitle(ctx, c.ID, "late") }},
		{"attach", func() error {
			return s.AttachSession(ctx, ProviderSession{ID: "late", ChatID: c.ID, Provider: "fixture"})
		}},
		{"options", func() error { return s.SetSessionOptions(ctx, c.ID, "session-one", "", []byte(`{}`)) }},
		{"switch", func() error {
			_, e := s.Switch(ctx, SwitchRequest{ChatID: c.ID, Provider: "fixture-target"}, host)
			return e
		}},
		{"brief", func() error { _, e := s.HandoffBrief(ctx, c.ID, 2, "unused-after-deletion"); return e }},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			if e := check.run(); !errors.Is(e, ErrChatDeleting) {
				t.Fatal(e)
			}
		})
	}
	list, err := s.ListChats(ctx, "", 100)
	if err != nil || len(list) != 0 {
		t.Fatal("ordinary catalog exposed deletion", err)
	}
	dir, err := s.ReadDirectory(ctx, DirectoryQuery{})
	if err != nil || len(dir.Chats) != 0 {
		t.Fatal("directory exposed deletion", err)
	}
	retries, err := s.ListDeletingChats(ctx, "", 100)
	if err != nil || len(retries) != 1 || retries[0].ChatID != c.ID || retries[0].Generation != c.Generation {
		t.Fatal("lost retry identity", retries, err)
	}
	if err = s.DeleteChat(ctx, c.ID, c.Generation); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Chat(ctx, c.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	if err = s.DeleteChat(ctx, c.ID, c.Generation); err != nil {
		t.Fatal("completed retry failed", err)
	}
}

type repeatDeletionByte struct{}

func (repeatDeletionByte) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	return len(p), nil
}

func TestDeleteCleanupFailureRetainsIdentityAfterSessionsGone(t *testing.T) {
	for _, folder := range []string{"history-exports", "pictures"} {
		t.Run(folder, func(t *testing.T) {
			s, c, _, _ := switchFixture(t)
			path := filepath.Join(s.root, folder)
			if err := os.WriteFile(path, []byte("invented cleanup obstruction"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := s.DeleteChat(t.Context(), c.ID, c.Generation); err == nil {
				t.Fatal("cleanup failure claimed success")
			}
			var sessions int
			if err := s.db.QueryRow("SELECT count(*) FROM provider_sessions WHERE chat_id=?", c.ID).Scan(&sessions); err != nil || sessions != 0 {
				t.Fatal(sessions, err)
			}
			root := s.root
			s.Close()
			s, err := Open(t.Context(), root)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			retries, err := s.ListDeletingChats(t.Context(), "", 1)
			if err != nil || len(retries) != 1 || retries[0].Generation != c.Generation {
				t.Fatal(retries, err)
			}
			if err = os.Rename(path, path+".preserved"); err != nil {
				t.Fatal(err)
			}
			if err = s.DeleteChat(t.Context(), c.ID, c.Generation); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDeletePreservesSharedPicturesAndOtherExports(t *testing.T) {
	s, c, _, _ := switchFixture(t)
	ctx := t.Context()
	other, err := s.CreateChat(ctx, Chat{ID: "unrelated", Title: "Keep"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AttachSession(ctx, ProviderSession{ID: "other-session", ChatID: other.ID, Provider: "fixture"}); err != nil {
		t.Fatal(err)
	}
	var shared Picture
	for i, id := range []string{c.ID, other.ID} {
		session := "session-one"
		if i == 1 {
			session = "other-session"
		}
		key, _, err := s.StartMessage(ctx, MessageInput{ChatID: id, SessionID: session, EventID: "picture", Role: "you"})
		if err != nil {
			t.Fatal(err)
		}
		shared, err = s.AddPicture(ctx, key, "image/png", strings.NewReader("invented shared picture"))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err = s.AddPicture(ctx, key, "image/png", strings.NewReader("invented private picture")); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir := filepath.Join(s.root, "history-exports")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 85; i++ {
		if err = os.WriteFile(filepath.Join(dir, handoffPrefix(c.ID, "target")+fmt.Sprint(i)+".md"), []byte("invented export"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"manual.md", handoffPrefix(other.ID, "target") + "1.md"} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.DeleteChat(ctx, c.ID, c.Generation); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatal("exports removed beyond ownership", len(entries), err)
	}
	pictures, err := os.ReadDir(filepath.Join(s.root, "pictures"))
	if err != nil || len(pictures) != 1 || pictures[0].Name() != shared.Hash {
		t.Fatal("shared resource lost or private resource retained", pictures, err)
	}
	file, err := s.OpenPicture(ctx, MessageKey{ChatID: other.ID, Seq: 1}, shared.Hash)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file)
	file.Close()
	if err != nil || !bytes.Equal(data, []byte("invented shared picture")) {
		t.Fatal(err)
	}
}

func TestDeleteCancelledAndOldMarkerRefusal(t *testing.T) {
	s, c, _, _ := switchFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.DeleteChat(ctx, c.ID, c.Generation); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.Chat(t.Context(), c.ID); err != nil {
		t.Fatal("cancel before mark mutated chat", err)
	}
	root := t.TempDir()
	path := filepath.Join(root, MarkerName)
	old := []byte("{\"format\":\"dinah-foundation\",\"version\":2}\n")
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), root); !errors.Is(err, ErrProfileFormat) {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(old, after) {
		t.Fatal("old marker changed", err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 1 {
		t.Fatal("old profile initialized")
	}
}
