package foundation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func workspaceFixture(t *testing.T) (*Store, Chat, SwitchHost, *[]string, WorkspaceContinuationRequest) {
	t.Helper()
	s, c, host, events := switchFixture(t)
	host.Allocate = func(ctx context.Context, target SwitchTarget) (ProviderSession, error) {
		*events = append(*events, "allocate")
		// Allocation runs before the destination is visible and outside SQL locks.
		if _, err := s.Chat(ctx, target.Chat.ID); err == nil {
			t.Fatal("uncommitted destination visible")
		}
		if _, err := s.Chat(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
		return ProviderSession{ID: "workspace-target", ChatID: target.Chat.ID, Provider: target.Provider, NativeID: "workspace-native", Options: target.Options}, nil
	}
	through, err := s.switchFence(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, c, host, events, WorkspaceContinuationRequest{ChatID: c.ID, Workspace: filepath.Join(t.TempDir(), "destination"), ExpectedGeneration: c.Generation, ExpectedThrough: through}
}

func TestWorkspaceContinuationAtomicIdentityAndSourceRetention(t *testing.T) {
	s, c, host, events, r := workspaceFixture(t)
	s.db.SetMaxOpenConns(1)
	result, err := s.ContinueWorkspace(t.Context(), r, host)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*events, []string{"end", "export", "allocate", "activated", "send", "release"}) {
		t.Fatal(*events)
	}
	destination := result.Attachment.Chat
	if destination.ID == c.ID || destination.Workspace != r.Workspace || destination.Title != c.Title || destination.Generation != 1 {
		t.Fatal(destination)
	}
	source, err := s.Chat(t.Context(), c.ID)
	if err != nil || source.ActiveSessionID != c.ActiveSessionID || source.Workspace != c.Workspace || source.Generation != c.Generation {
		t.Fatal(source, err)
	}
	parent, _, err := s.ContinuationLinks(t.Context(), destination.ID)
	if err != nil || parent.Source != c.ID || parent.Destination != destination.ID || parent.Through != r.ExpectedThrough {
		t.Fatal(parent, err)
	}
	recipient, current, err := s.ContinuationIdentity(t.Context(), destination.ID)
	if err != nil || recipient != c.ID || current != destination.ID {
		t.Fatal(recipient, current, err)
	}
	page, err := s.ReadMessages(t.Context(), destination.ID, 0, 10)
	if err != nil || len(page.Messages) != 0 {
		t.Fatal("copied source messages", page, err)
	}
	path, err := s.ActiveHandoffPath(t.Context(), destination.ID, result.Attachment.Session.ID, 1)
	if err != nil || path != result.ExportPath {
		t.Fatal(path, err)
	}
	f, _, err := s.OpenActiveHandoff(t.Context(), destination.ID, result.Attachment.Session.ID, 1, path)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err = s.ContinueWorkspace(t.Context(), r, host); !errors.Is(err, ErrSwitchChanged) {
		t.Fatal("second child allowed", err)
	}
}

func TestWorkspaceContinuationFailuresKeepSource(t *testing.T) {
	for _, stage := range []string{"allocation", "stale", "submission"} {
		t.Run(stage, func(t *testing.T) {
			s, c, host, _, r := workspaceFixture(t)
			sentinel := errors.New("invented failure")
			allocate := host.Allocate
			host.Allocate = func(ctx context.Context, target SwitchTarget) (ProviderSession, error) {
				if stage == "allocation" {
					return ProviderSession{}, sentinel
				}
				p, err := allocate(ctx, target)
				if stage == "stale" {
					_, err = s.db.ExecContext(ctx, "UPDATE chats SET generation=generation+1 WHERE id=?", c.ID)
				}
				return p, err
			}
			if stage == "submission" {
				host.Send = func(context.Context, SwitchDelivery) (SwitchSendStatus, error) { return SwitchSendRejected, sentinel }
			}
			result, err := s.ContinueWorkspace(t.Context(), r, host)
			if err == nil {
				t.Fatal("failure lost")
			}
			source, readErr := s.Chat(t.Context(), c.ID)
			if readErr != nil || source.ActiveSessionID != c.ActiveSessionID {
				t.Fatal(source, readErr)
			}
			_, child, readErr := s.ContinuationLinks(t.Context(), c.ID)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if stage == "submission" {
				if child.Destination == "" {
					t.Fatal("committed failed target lost")
				}
				status, e := s.SwitchOutcome(t.Context(), child.Destination)
				if e != nil || status != SwitchSendRejected {
					t.Fatal(status, e)
				}
				if _, e = os.Stat(result.ExportPath); e != nil {
					t.Fatal(e)
				}
			} else {
				if child.Destination != "" {
					t.Fatal("failed preparation published link")
				}
				var count int
				if e := s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM chats").Scan(&count); e != nil || count != 1 {
					t.Fatal(count, e)
				}
				files, e := os.ReadDir(filepath.Join(s.root, "history-exports"))
				if e != nil || len(files) != 0 {
					t.Fatal(files, e)
				}
			}
		})
	}
}

func TestWorkspaceContinuationRejectsStaleFenceBeforeAllocation(t *testing.T) {
	s, _, host, events, r := workspaceFixture(t)
	r.ExpectedThrough++
	if _, err := s.ContinueWorkspace(t.Context(), r, host); !errors.Is(err, ErrSwitchChanged) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*events, []string{"end", "release"}) {
		t.Fatal(*events)
	}
}

func TestWorkspaceContinuationFreezesSourceAndRetainsDeletedHistory(t *testing.T) {
	s, c, host, _, r := workspaceFixture(t)
	result, err := s.ContinueWorkspace(t.Context(), r, host)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.AppendMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: c.ActiveSessionID, EventID: "late", Role: "you", Text: strings.NewReader("late")}); !errors.Is(err, ErrContinuedChat) {
		t.Fatal(err)
	}
	drained := false
	if err = s.DeleteChatWithLifecycle(t.Context(), c.ID, c.Generation, false, func(context.Context) error { drained = true; return nil }); err != nil || !drained {
		t.Fatal(err, drained)
	}
	if _, err = s.Chat(t.Context(), c.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("deleted source visible", err)
	}
	key := MessageKey{ChatID: c.ID, Seq: r.ExpectedThrough}
	if _, err = s.ReadText(t.Context(), key, "text", 0); err == nil {
		t.Fatal("ordinary deleted-source read accepted")
	}
	part, err := s.ReadHistoryTextAtFence(t.Context(), result.Attachment.Chat.ID, key, r.ExpectedThrough, "text", 0)
	if err != nil || part.Text == "" {
		t.Fatal(part, err)
	}
	if err = s.DeleteChat(t.Context(), result.Attachment.Chat.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecipientHead(t.Context(), c.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("deleted source revived", err)
	}
	drainHistoryReclamation(t, s)
	var count int
	if err = s.db.QueryRow("SELECT count(*) FROM chats").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestWorkspaceContinuationRepeatedMovesRetainRecipientAndFences(t *testing.T) {
	s, c, host, _, r := workspaceFixture(t)
	first, err := s.ContinueWorkspace(t.Context(), r, host)
	if err != nil {
		t.Fatal(err)
	}
	destination := first.Attachment.Chat
	key, err := s.AppendMessage(t.Context(), MessageInput{ChatID: destination.ID, SessionID: first.Attachment.Session.ID, EventID: "new-task", Role: "you", Text: strings.NewReader("invented next task")})
	if err != nil {
		t.Fatal(err)
	}
	host.Allocate = func(_ context.Context, target SwitchTarget) (ProviderSession, error) {
		return ProviderSession{ID: NewID(), ChatID: target.Chat.ID, Provider: target.Provider, NativeID: NewID()}, nil
	}
	second, err := s.ContinueWorkspace(t.Context(), WorkspaceContinuationRequest{ChatID: destination.ID, Workspace: filepath.Join(t.TempDir(), "third"), ExpectedGeneration: 1, ExpectedThrough: key.Seq}, host)
	if err != nil {
		t.Fatal(err)
	}
	segments, err := s.HistorySegments(t.Context(), second.Attachment.Chat.ID, 0)
	want := []HistorySegment{{ChatID: c.ID, Through: r.ExpectedThrough}, {ChatID: destination.ID, Through: key.Seq}, {ChatID: second.Attachment.Chat.ID, Through: 0}}
	if err != nil || !reflect.DeepEqual(segments, want) {
		t.Fatal(segments, err)
	}
	root, leaf, err := s.ContinuationIdentity(t.Context(), c.ID)
	if err != nil || root != c.ID || leaf != second.Attachment.Chat.ID {
		t.Fatal(root, leaf, err)
	}
	// A second store connection observes the durable route without runtime state.
	reopened, err := Open(t.Context(), s.root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	root, leaf, err = reopened.ContinuationIdentity(t.Context(), destination.ID)
	if err != nil || root != c.ID || leaf != second.Attachment.Chat.ID {
		t.Fatal(root, leaf, err)
	}
	if err = s.WithChatAdmission(t.Context(), c.ID, c.ActiveSessionID, c.Generation, func(Chat) error { return fmt.Errorf("historical chat admitted") }); !errors.Is(err, ErrContinuedChat) {
		t.Fatal(err)
	}
}

func TestWorkspaceContinuationHistoryAuthorizationKeepsOriginalKeys(t *testing.T) {
	s, c, host, _, r := workspaceFixture(t)
	result, err := s.ContinueWorkspace(t.Context(), r, host)
	if err != nil {
		t.Fatal(err)
	}
	destination := result.Attachment.Chat.ID
	if err = s.AuthorizeHistoryMessage(t.Context(), destination, MessageKey{ChatID: c.ID, Seq: r.ExpectedThrough}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []MessageKey{{ChatID: c.ID, Seq: r.ExpectedThrough + 1}, {ChatID: "unrelated", Seq: 1}, {ChatID: destination, Seq: 1}} {
		if err = s.AuthorizeHistoryMessage(t.Context(), destination, key); !errors.Is(err, ErrHandoffDenied) {
			t.Fatal(key, err)
		}
	}
	key, err := s.AppendMessage(t.Context(), MessageInput{ChatID: destination, SessionID: result.Attachment.Session.ID, EventID: "destination-task", Role: "you", Text: strings.NewReader("invented destination task")})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AuthorizeHistoryMessage(t.Context(), destination, key); err != nil {
		t.Fatal(err)
	}
	if err = s.AuthorizeHistoryMessage(t.Context(), c.ID, key); !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("source can read descendant", err)
	}
	if err = s.AuthorizeHistoryMessageAtFence(t.Context(), destination, MessageKey{ChatID: c.ID, Seq: r.ExpectedThrough}, r.ExpectedThrough+1); !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("ancestor cursor fence widened", err)
	}
	if err = s.AuthorizeHistoryMessageAtFence(t.Context(), destination, MessageKey{ChatID: c.ID, Seq: r.ExpectedThrough}, r.ExpectedThrough); err != nil {
		t.Fatal(err)
	}
	if err = s.AuthorizeHistoryMessageAtFence(t.Context(), destination, key, key.Seq-1); !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("cursor ceiling ignored", err)
	}
}
