package foundation

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestRecyclePinsRemainScopedAndClearInBoundedBatches(t *testing.T) {
	s, chat, _, _, _ := workspaceFixture(t)
	now := time.Now().UTC()
	entry, err := s.BeginRecycle(t.Context(), chat.ID, chat.Generation, now)
	if err != nil {
		t.Fatal(err)
	}
	pin := RecyclePin{WorkspaceID: "invented-workspace", Value: json.RawMessage(fmt.Sprintf(`{"kind":"chat","session":%q,"title":"Invented pin"}`, chat.ID))}
	for i := 0; i < 40; i++ {
		pin.Position = i
		if err = s.SaveRecyclePin(t.Context(), chat.ID, entry.Token, pin); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.SaveRecyclePin(t.Context(), chat.ID, entry.Token, pin); err != nil {
		t.Fatal("identical retry refused", err)
	}
	changed := pin
	changed.Value = json.RawMessage(fmt.Sprintf(`{"kind":"chat","session":%q,"title":"Changed"}`, chat.ID))
	if err = s.SaveRecyclePin(t.Context(), chat.ID, entry.Token, changed); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("snapshot silently replaced", err)
	}
	changed.Value = json.RawMessage(`{"kind":"chat","session":"another-chat"}`)
	if err = s.SaveRecyclePin(t.Context(), chat.ID, entry.Token, changed); !errors.Is(err, ErrInvalid) {
		t.Fatal("unowned pin accepted", err)
	}
	pins, err := s.RecyclePins(t.Context(), chat.ID, entry.Token, "", -1, 32)
	if err != nil || len(pins) != 32 || pins[31].Position != 31 {
		t.Fatal(pins, err)
	}
	pins, err = s.RecyclePins(t.Context(), chat.ID, entry.Token, pins[31].WorkspaceID, pins[31].Position, 32)
	if err != nil || len(pins) != 8 {
		t.Fatal(pins, err)
	}
	for _, transition := range [][2]string{{"retaining", "retained"}, {"retained", "restoring"}, {"restoring", "restored_cleanup"}} {
		if err = s.AdvanceRecycle(t.Context(), chat.ID, entry.Token, transition[0], transition[1], now); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.PublishRecycleRestore(t.Context(), chat.ID, entry.Token, now); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("restore discarded snapshots without bounded cleanup", err)
	}
	for _, want := range []int64{32, 8, 0} {
		if n, e := s.ClearRestoredPinsBatch(t.Context(), chat.ID, entry.Token); e != nil || n != want {
			t.Fatal(n, e, want)
		}
	}
	if err = s.PublishRecycleRestore(t.Context(), chat.ID, entry.Token, now); err != nil {
		t.Fatal(err)
	}
}

func TestRecycleAttachmentChronologyAndOwnedNativeProgress(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	id := chats[0].ID
	// An imported old attachment has no recorded chronology. Do not assign one.
	if _, err := s.db.Exec("DELETE FROM provider_attachment_order WHERE chat_id=?", id); err != nil {
		t.Fatal(err)
	}
	for _, session := range []string{"z-first-native", "a-second-native"} {
		if _, err := s.db.Exec("INSERT INTO provider_sessions(id,chat_id,provider,native_id,model,options) VALUES(?,?,? ,?,'',?)", session, id, "invented", session, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	entry, err := s.BeginRecycle(t.Context(), id, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	items := []RecycleAttachment{}
	after := ""
	for i := 0; i < 4; i++ {
		page, e := s.RecycleAttachments(t.Context(), id, entry.Token, after, 1)
		if e != nil {
			t.Fatal(e)
		}
		if len(page) == 0 {
			break
		}
		items = append(items, page[0])
		after = page[0].SessionID
	}
	if len(items) != 3 {
		t.Fatal(items)
	}
	for _, item := range items {
		switch item.SessionID {
		case "z-first-native":
			if !item.OrderKnown || item.Order != 1 {
				t.Fatal(item)
			}
		case "a-second-native":
			if !item.OrderKnown || item.Order != 2 {
				t.Fatal(item)
			}
		default:
			if item.OrderKnown || item.Order != 0 {
				t.Fatal("legacy chronology fabricated", item)
			}
		}
	}
	result := RecycleNativeResult{Deletion: "unsupported", CopyRemains: true, Reason: "Invented unsupported capability"}
	if err = s.RecordRecycleNativeResult(t.Context(), id, entry.Token, items[0].SessionID, result); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("native outcome admitted before finalization", err)
	}
	if err = s.AdvanceRecycle(t.Context(), id, entry.Token, "retaining", "retained", now); err != nil {
		t.Fatal(err)
	}
	if err = s.BeginRecycleFinalization(t.Context(), id, entry.Token, RecycleExpiry, now); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("premature expiry accepted", err)
	}
	if err = s.BeginRecycleFinalization(t.Context(), id, entry.Token, RecycleExpiry, now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err = s.AdvanceRecycle(t.Context(), id, entry.Token, "retained", "restoring", now); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("restore raced past finalization", err)
	}
	if err = s.RecordRecycleNativeResult(t.Context(), id, entry.Token, chats[2].ActiveSessionID, result); !errors.Is(err, ErrInvalid) {
		t.Fatal("another chat's native identity admitted", err)
	}
	if err = s.RecordRecycleNativeResult(t.Context(), id, entry.Token, items[0].SessionID, result); err != nil {
		t.Fatal(err)
	}
	if err = s.RecordRecycleNativeResult(t.Context(), id, entry.Token, items[0].SessionID, result); err != nil {
		t.Fatal("idempotent native outcome refused", err)
	}
	page, err := s.RecycleAttachments(t.Context(), id, entry.Token, "", 32)
	if err != nil || page[0].NativeResult == nil || *page[0].NativeResult != result {
		t.Fatal(page, err)
	}
}
