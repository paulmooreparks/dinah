package foundation

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func drainHistoryReclamation(t *testing.T, s *Store) {
	t.Helper()
	for batches := 0; batches < 1000; batches++ {
		pending, err := s.PendingHistoryReclamation(t.Context(), "", 32)
		if err != nil {
			t.Fatal(err)
		}
		if len(pending) == 0 {
			return
		}
		for _, id := range pending {
			if _, err = s.ReclaimHistoryBatch(t.Context(), id); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Fatal("reclamation did not terminate")
}

func historyChainFixture(t *testing.T) (*Store, []Chat, SwitchHost, WorkspaceContinuationRequest) {
	t.Helper()
	s, a, host, _, r := workspaceFixture(t)
	host.Allocate = func(_ context.Context, target SwitchTarget) (ProviderSession, error) {
		return ProviderSession{ID: NewID(), ChatID: target.Chat.ID, Provider: target.Provider, NativeID: NewID()}, nil
	}
	chats := []Chat{a}
	for i := 0; i < 2; i++ {
		request := WorkspaceContinuationRequest{ChatID: chats[i].ID, Workspace: filepath.Join(t.TempDir(), "destination"), ExpectedGeneration: 1, ExpectedThrough: 1}
		next, err := s.ContinueWorkspace(t.Context(), request, host)
		if err != nil {
			t.Fatal(err)
		}
		chats = append(chats, next.Attachment.Chat)
		if _, err = s.AppendMessage(t.Context(), MessageInput{ChatID: next.Attachment.Chat.ID, SessionID: next.Attachment.Session.ID, EventID: NewID(), Role: "you", Text: strings.NewReader("Invented inherited segment")}); err != nil {
			t.Fatal(err)
		}
	}
	return s, chats, host, r
}

func TestRetainedHistoryDeletionOrdersAndLastOwnerReclamation(t *testing.T) {
	for _, order := range [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		t.Run(strings.Join([]string{string(rune('A' + order[0])), string(rune('A' + order[1])), string(rune('A' + order[2]))}, ""), func(t *testing.T) {
			s, chats, _, _ := historyChainFixture(t)
			visible := []bool{true, true, true}
			for _, index := range order {
				if err := s.DeleteChat(t.Context(), chats[index].ID, 1); err != nil {
					t.Fatal(err)
				}
				visible[index] = false
				if _, err := s.Chat(t.Context(), chats[index].ID); !errors.Is(err, sql.ErrNoRows) {
					t.Fatal("deleted chat visible", err)
				}
				directory, err := s.ReadDirectory(t.Context(), DirectoryQuery{})
				if err != nil {
					t.Fatal(err)
				}
				for _, chat := range directory.Chats {
					if chat.ID == chats[index].ID {
						t.Fatal("deleted chat listed")
					}
				}
				head := ""
				for i, survives := range visible {
					if !survives {
						continue
					}
					head = chats[i].ID
					segments, e := s.HistorySegments(t.Context(), chats[i].ID, 0)
					if e != nil || len(segments) != i+1 {
						t.Fatal(segments, e)
					}
					for j, segment := range segments {
						if segment.ChatID != chats[j].ID || segment.Through != 1 {
							t.Fatal(segment)
						}
						part, e := s.ReadHistoryTextAtFence(t.Context(), chats[i].ID, MessageKey{ChatID: segment.ChatID, Seq: 1}, 1, "text", 0)
						if e != nil || part.Text == "" {
							t.Fatal(part, e)
						}
					}
				}
				current, e := s.RecipientHead(t.Context(), chats[0].ID)
				if head == "" {
					if !errors.Is(e, sql.ErrNoRows) {
						t.Fatal(current, e)
					}
				} else if e != nil || current != head {
					t.Fatal(current, head, e)
				}
				drainHistoryReclamation(t, s)
			}
			var count int
			if err := s.db.QueryRow("SELECT count(*) FROM chats").Scan(&count); err != nil || count != 0 {
				t.Fatal(count, err)
			}
		})
	}
}

func TestDeletingHiddenMiddleAndLeafClearsSurvivingSourceEdge(t *testing.T) {
	s, chats, host, r := historyChainFixture(t)
	for _, index := range []int{1, 2} {
		if err := s.DeleteChat(t.Context(), chats[index].ID, 1); err != nil {
			t.Fatal(err)
		}
	}
	_, child, err := s.ContinuationLinks(t.Context(), chats[0].ID)
	if err != nil || child.Destination != "" {
		t.Fatal(child, err)
	}
	segments, err := s.HistorySegments(t.Context(), chats[0].ID, 0)
	if err != nil || !reflect.DeepEqual(segments, []HistorySegment{{ChatID: chats[0].ID, Through: 1}}) {
		t.Fatal(segments, err)
	}
	r.Workspace = filepath.Join(t.TempDir(), "new-destination")
	if _, err = s.ContinueWorkspace(t.Context(), r, host); err != nil {
		t.Fatal("surviving source cannot continue again", err)
	}
}

func TestRetainedReclamationOwnedWorkerResumesAndJoins(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	for _, chat := range chats {
		if err := s.DeleteChat(t.Context(), chat.ID, 1); err != nil {
			t.Fatal(err)
		}
	}
	reclaimed := make(chan string, 3)
	failures := make(chan error, 1)
	stop := s.StartHistoryReclamation(t.Context(), func(id string) { reclaimed <- id }, func(_ string, err error) {
		select {
		case failures <- err:
		default:
		}
	})
	defer stop()
	for i := 0; i < 3; i++ {
		select {
		case <-reclaimed:
		case err := <-failures:
			t.Fatal(err)
		case <-time.After(5 * time.Second):
			t.Fatal("owned reclamation did not complete")
		}
	}
	stop()
	pending, err := s.PendingHistoryReclamation(t.Context(), "", 32)
	if err != nil || len(pending) != 0 {
		t.Fatal(pending, err)
	}
	// A fresh owner over the same durable queue finds no speculative work.
	stop = s.StartHistoryReclamation(t.Context(), nil, func(_ string, err error) { t.Errorf("empty resumed worker: %v", err) })
	stop()
}

func TestRetainedPictureAndProviderRequireVisibleOwner(t *testing.T) {
	s, source, host, _, r := workspaceFixture(t)
	key, _, err := s.StartMessage(t.Context(), MessageInput{ChatID: source.ID, SessionID: source.ActiveSessionID, EventID: "picture-task", Role: "you"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AppendToMessage(t.Context(), key, "text", strings.NewReader("Invented picture task")); err != nil {
		t.Fatal(err)
	}
	picture, err := s.AddPicture(t.Context(), key, "image/png", strings.NewReader("invented retained picture"))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CompleteMessage(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	r.ExpectedThrough = key.Seq
	next, err := s.ContinueWorkspace(t.Context(), r, host)
	if err != nil {
		t.Fatal(err)
	}
	owner := next.Attachment.Chat.ID
	if err = s.DeleteChat(t.Context(), source.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = s.OpenPicture(t.Context(), key, picture.Hash); err == nil {
		t.Fatal("deleted source granted ordinary picture access")
	}
	if _, err = s.Session(t.Context(), source.ActiveSessionID); err == nil {
		t.Fatal("deleted source granted ordinary session access")
	}
	file, err := s.OpenHistoryPictureAtFence(t.Context(), owner, key, key.Seq, picture.Hash)
	if err != nil {
		t.Fatal(err)
	}
	bytes, err := io.ReadAll(file)
	file.Close()
	if err != nil || string(bytes) != "invented retained picture" {
		t.Fatal(err)
	}
	provider, err := s.HistoryProviderAtFence(t.Context(), owner, key, key.Seq)
	if err != nil || provider.ID != source.ActiveSessionID {
		t.Fatal(provider, err)
	}
	if _, err = s.OpenHistoryPictureAtFence(t.Context(), owner, key, key.Seq+1, picture.Hash); !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("picture ancestor fence widened", err)
	}
	if err = s.DeleteChat(t.Context(), owner, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = s.OpenHistoryPictureAtFence(t.Context(), owner, key, key.Seq, picture.Hash); err == nil {
		t.Fatal("deleted owner retained access")
	}
	drainHistoryReclamation(t, s)
}
