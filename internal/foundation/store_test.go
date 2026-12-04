package foundation

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func newTestStore(t *testing.T) (*Store, Chat) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	if err := InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c, err := s.CreateChat(ctx, Chat{Workspace: t.TempDir(), Title: "Invented chat"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AttachSession(ctx, ProviderSession{ID: "session-one", ChatID: c.ID, Provider: "fixture", NativeID: "different-native-id"}); err != nil {
		t.Fatal(err)
	}
	return s, c
}

func TestMarkerRefusesWithoutMutation(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "untouched.txt")
	if err := os.WriteFile(file, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(context.Background(), root); !errors.Is(err, ErrProfileFormat) {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 1 {
		t.Fatal("unmarked profile changed")
	}
	if err := InitFresh(context.Background(), root); !errors.Is(err, ErrProfileFormat) {
		t.Fatal(err)
	}
}

func TestStreamRangesIdentityAndTypedContent(t *testing.T) {
	s, c := newTestStore(t)
	ctx := context.Background()
	text := strings.Repeat("Invented 🐘 中 é\n", 150000)
	key, err := s.AppendMessage(ctx, MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "event-one", Role: "agent", Text: strings.NewReader(text), Content: map[string]io.Reader{"tool_output": strings.NewReader(text)}})
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.AppendMessage(ctx, MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "event-one", Role: "agent", Text: strings.NewReader(text)})
	if err != nil || again != key {
		t.Fatal(again, err)
	}
	page, err := s.ReadMessages(ctx, c.ID, 0, 64)
	if err != nil || len(page.Messages) != 1 || page.Messages[0].TextBytes != int64(len(text)) || len(page.Messages[0].Text) > 2048 {
		t.Fatal(page, err)
	}
	for _, kind := range []string{"text", "tool_output"} {
		var got strings.Builder
		var offset int64
		for {
			part, err := s.ReadText(ctx, key, kind, offset)
			if err != nil {
				t.Fatal(err)
			}
			if len(part.Text) > ChunkBytes || !utf8.ValidString(part.Text) {
				t.Fatal("invalid bounded UTF-8 range")
			}
			got.WriteString(part.Text)
			if part.Done {
				break
			}
			if part.Next <= offset {
				t.Fatal("no progress")
			}
			offset = part.Next
		}
		if got.String() != text {
			t.Fatalf("%s differs", kind)
		}
	}
	var count, max int
	if err = s.db.QueryRow("SELECT count(*),max(length(bytes)) FROM message_text").Scan(&count, &max); err != nil || count < 2 || max > ChunkBytes {
		t.Fatal(count, max, err)
	}
}

type failedReader struct{}

func (failedReader) Read([]byte) (int, error) { return 0, errors.New("invented source failure") }
func TestIncompleteReplayRefuses(t *testing.T) {
	s, c := newTestStore(t)
	in := MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "interrupted", Role: "context", Text: io.MultiReader(strings.NewReader(strings.Repeat("x", 2<<20)), failedReader{})}
	if _, err := s.AppendMessage(context.Background(), in); err == nil {
		t.Fatal("reader failure accepted")
	}
	in.Text = strings.NewReader("retry")
	if _, err := s.AppendMessage(context.Background(), in); !errors.Is(err, ErrIncompleteReplay) {
		t.Fatal(err)
	}
}

func TestFoundationPromptReferencesPageWithoutBodies(t *testing.T) {
	s, chat := newTestStore(t)
	ctx := context.Background()
	for n := 0; n < 70; n++ {
		role := "you"
		if n%2 == 0 {
			role = "agent"
		}
		if _, err := s.AppendMessage(ctx, MessageInput{ChatID: chat.ID, SessionID: "session-one", EventID: NewID(), Role: role, Text: strings.NewReader("An invented prompt")}); err != nil {
			t.Fatal(err)
		}
	}
	refs, err := s.ReadPrompts(ctx, chat.ID, 0, false)
	if err != nil || len(refs) != 32 || refs[0].Seq != 70 || refs[31].Seq != 8 {
		t.Fatal(refs, err)
	}
	older, err := s.ReadPrompts(ctx, chat.ID, 8, false)
	if err != nil || len(older) != 3 || older[0].Seq != 6 || older[2].Seq != 2 {
		t.Fatal(older, err)
	}
	newer, err := s.ReadPrompts(ctx, chat.ID, 64, true)
	if err != nil || len(newer) != 3 || newer[0].Seq != 66 || newer[2].Seq != 70 {
		t.Fatal(newer, err)
	}
}
