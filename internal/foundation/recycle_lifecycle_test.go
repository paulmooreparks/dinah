package foundation

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

var errInvalidBusy = errors.New("invented busy refusal")

// A chat that is busy is refused with the host's own error and is left exactly as
// it was: visible, with no reservation and no drain.
func TestRecycleLifecycleRefusesABusyChatWithoutHidingIt(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	now := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	drained := false
	_, err := s.RecycleChatWithLifecycle(t.Context(), chats[2].ID, 1, now,
		func() error { return errInvalidBusy },
		func(context.Context) error { drained = true; return nil })
	if !errors.Is(err, errInvalidBusy) || drained {
		t.Fatalf("busy chat: %v, drained %v", err, drained)
	}
	if _, err = s.Chat(t.Context(), chats[2].ID); err != nil {
		t.Fatalf("a refused chat was hidden: %v", err)
	}
	if _, err = s.RecycleEntry(t.Context(), chats[2].ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("a refusal left a reservation: %v", err)
	}
}

// A drain that fails leaves the chat visible with no reservation. A drain that
// succeeds is followed by the reservation, as BeginRecycle writes it.
func TestRecycleLifecycleDrainsThenReserves(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	now := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	failed := errors.New("invented drain failure")
	if _, err := s.RecycleChatWithLifecycle(t.Context(), chats[2].ID, 1, now, func() error { return nil }, func(context.Context) error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("failed drain: %v", err)
	}
	if _, err := s.Chat(t.Context(), chats[2].ID); err != nil {
		t.Fatalf("a failed drain hid the chat: %v", err)
	}
	var order []string
	entry, err := s.RecycleChatWithLifecycle(t.Context(), chats[2].ID, 1, now,
		func() error { order = append(order, "busy"); return nil },
		func(context.Context) error { order = append(order, "drain"); return nil })
	if err != nil || entry.Phase != "retaining" || len(order) != 2 || order[0] != "busy" || order[1] != "drain" {
		t.Fatalf("entry %+v, order %v, %v", entry, order, err)
	}
	if _, err = s.Chat(t.Context(), chats[2].ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("a reserved chat remained visible: %v", err)
	}
	// A stale generation is refused before the host is asked anything.
	asked := false
	if _, err = s.RecycleChatWithLifecycle(t.Context(), chats[1].ID, 99, now, func() error { asked = true; return nil }, func(context.Context) error { return nil }); !errors.Is(err, ErrSwitchChanged) || asked {
		t.Fatalf("stale generation: %v, asked %v", err, asked)
	}
}

// While the host's drain runs, an admission for the chat waits behind it, and once
// the reservation is written it finds the chat unavailable: no run can be admitted
// between the busy check, the drain and the reservation.
func TestRecycleLifecycleExcludesAnAdmissionWhileItDrains(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	chat, err := s.Chat(t.Context(), chats[2].ID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, e := s.RecycleChatWithLifecycle(t.Context(), chat.ID, chat.Generation, now, func() error { return nil }, func(context.Context) error {
			close(entered)
			<-release
			return nil
		})
		done <- e
	}()
	<-entered
	admitted := make(chan error, 1)
	registered := false
	go func() {
		admitted <- s.WithChatAdmission(t.Context(), chat.ID, chat.ActiveSessionID, chat.Generation, func(Chat) error { registered = true; return nil })
	}()
	select {
	case e := <-admitted:
		t.Fatalf("an admission got through while the chat drained: %v", e)
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if e := <-admitted; !errors.Is(e, sql.ErrNoRows) || registered {
		t.Fatalf("the admission that waited was not refused: %v, registered %v", e, registered)
	}
}
