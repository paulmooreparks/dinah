package foundation

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecycledIntermediateAllowsRevertedHeadToContinue(t *testing.T) {
	s, chats, host, _ := historyChainFixture(t)
	now := time.Now().UTC()
	var recycled RecycleEntry
	for _, index := range []int{1, 2} {
		entry, err := s.BeginRecycle(t.Context(), chats[index].ID, 1, now)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.AdvanceRecycle(t.Context(), entry.ChatID, entry.Token, "retaining", "retained", now); err != nil {
			t.Fatal(err)
		}
		if index == 1 {
			recycled = entry
		} else {
			if err = s.BeginRecycleFinalization(t.Context(), entry.ChatID, entry.Token, RecycleDeleteNow, now); err != nil {
				t.Fatal(err)
			}
			recordInventedNativeResults(t, s, entry)
			finishRecycleMetadata(t, s, entry)
		}
	}
	if head, err := s.RecipientHead(t.Context(), chats[0].ID); err != nil || head != chats[0].ID {
		t.Fatal(head, err)
	}
	if _, err := s.AppendMessage(t.Context(), MessageInput{ChatID: chats[0].ID, SessionID: chats[0].ActiveSessionID, EventID: "new-root-branch-content", Role: "you", Text: strings.NewReader("Invented content after original branch")}); err != nil {
		t.Fatal(err)
	}
	next, err := s.ContinueWorkspace(t.Context(), WorkspaceContinuationRequest{ChatID: chats[0].ID, Workspace: filepath.Join(t.TempDir(), "new-destination"), ExpectedGeneration: 1, ExpectedThrough: 2}, host)
	if err != nil {
		t.Fatal("reverted active head cannot continue while intermediate history remains restorable", err)
	}
	destination := next.Attachment.Chat.ID
	_, child, err := s.ContinuationLinks(t.Context(), chats[0].ID)
	if err != nil || child.Destination != destination {
		t.Fatal("singular child followed a historical branch", child, err)
	}
	after, found := "", map[string]HistoricalContinuationChild{}
	for i := 0; i < 2; i++ {
		page, e := s.HistoricalContinuationChildren(t.Context(), chats[0].ID, after, 1)
		if e != nil || len(page.Children) != 1 || page.HasMore != (i == 0) {
			t.Fatal(page, e)
		}
		found[page.Children[0].Destination] = page.Children[0]
		after = page.After
	}
	if found[chats[1].ID].Visible || !found[chats[1].ID].InRecycleBin || !found[destination].Visible || found[chats[1].ID].Through != 1 || found[destination].Through != 2 {
		t.Fatal(found)
	}
	for _, transition := range [][2]string{{"retained", "restoring"}, {"restoring", "restored_cleanup"}} {
		if err = s.AdvanceRecycle(t.Context(), recycled.ChatID, recycled.Token, transition[0], transition[1], now); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.PublishRecycleRestore(t.Context(), recycled.ChatID, recycled.Token, now); err != nil {
		t.Fatal(err)
	}
	if head, e := s.RecipientHead(t.Context(), chats[0].ID); e != nil || head != destination {
		t.Fatal("restored historical branch took the recipient head", head, e)
	}
	parent, child, err := s.ContinuationLinks(t.Context(), chats[1].ID)
	if err != nil || parent.Source != chats[0].ID || child.Destination != "" {
		t.Fatal(parent, child, err)
	}
	segments, err := s.HistorySegments(t.Context(), chats[1].ID, 0)
	if err != nil || len(segments) != 2 || segments[0].ChatID != chats[0].ID || segments[0].Through != 1 {
		t.Fatal("restored branch lost immutable ancestry", segments, err)
	}
	segments, err = s.HistorySegments(t.Context(), destination, 0)
	if err != nil || len(segments) != 2 || segments[1].ChatID != destination || segments[0].Through != 2 {
		t.Fatal("new branch inherited a sibling", segments, err)
	}
	if err = s.AuthorizeHistoryMessageAtFence(t.Context(), destination, MessageKey{ChatID: chats[1].ID, Seq: 1}, 1); !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("sibling history became readable", err)
	}
	if err = s.AuthorizeHistoryMessageAtFence(t.Context(), chats[1].ID, MessageKey{ChatID: chats[0].ID, Seq: 2}, 1); !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("old branch fence widened to later root content", err)
	}
}
