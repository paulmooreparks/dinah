package bus

import (
	"context"
	"errors"
	"testing"
)

func originFixture(t *testing.T) (*Bus, []Session) {
	t.Helper()
	b, root := open(t)
	ws := workspace(t, root, "origins")
	var chats []Session
	for _, name := range []string{"Lead", "Member"} {
		s, err := b.RegisterSession(context.Background(), WindowSessionPrefix+"origin-"+name, ws, name)
		if err != nil {
			t.Fatal(err)
		}
		chats = append(chats, s)
	}
	return b, chats
}

// A retried keyed group returns the room the first attempt made and makes no
// second room, and an origin that made nothing reads as not found.
func TestKeyedGroupRetryReturnsTheSameRoom(t *testing.T) {
	ctx := context.Background()
	b, chats := originFixture(t)
	if _, _, err := b.OperationOrigin(ctx, "op\x00review"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unused origin = %v, want not found", err)
	}
	key, created, err := b.CreateKeyedGroup(ctx, "op\x00review", "Review", []string{chats[0].ID, chats[1].ID}, NoTurnBudget)
	if err != nil || !created {
		t.Fatalf("first keyed group = %q, %v, %v", key, created, err)
	}
	again, created, err := b.CreateKeyedGroup(ctx, "op\x00review", "Review", []string{chats[0].ID, chats[1].ID}, NoTurnBudget)
	if err != nil || created || again != key {
		t.Fatalf("retried keyed group = %q, %v, %v; want %q, not created", again, created, err, key)
	}
	kind, resource, err := b.OperationOrigin(ctx, "op\x00review")
	if err != nil || kind != "group" || resource != key {
		t.Fatalf("origin = %q %q %v", kind, resource, err)
	}
	members, err := b.RoomMembers(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 3 {
		t.Fatalf("members = %+v, want the person and both chats", members)
	}
}

// A keyed group never joins a group the person already has with the same
// title, and the refusal leaves no origin behind.
func TestKeyedGroupRefusesAnEqualTitle(t *testing.T) {
	ctx := context.Background()
	b, chats := originFixture(t)
	if _, err := b.CreateGroup(ctx, Sender{}, "Review", []string{chats[0].ID}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.CreateKeyedGroup(ctx, "op\x00review", "review", []string{chats[1].ID}, NoTurnBudget); !errors.Is(err, ErrGroupTitleTaken) {
		t.Fatalf("equal title = %v, want ErrGroupTitleTaken", err)
	}
	if _, _, err := b.OperationOrigin(ctx, "op\x00review"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("refused origin = %v, want not found", err)
	}
}

// A keyed send reaches its chat once; a retry with the same origin returns
// the first message and sends nothing more.
func TestKeyedSendIsOnceOnly(t *testing.T) {
	ctx := context.Background()
	b, chats := originFixture(t)
	id, sent, err := b.SendKeyedFromPerson(ctx, "op\x00brief:lead", chats[0].ID, "Research the workspace.")
	if err != nil || !sent || id == 0 {
		t.Fatalf("first send = %d, %v, %v", id, sent, err)
	}
	again, sent, err := b.SendKeyedFromPerson(ctx, "op\x00brief:lead", chats[0].ID, "Research the workspace.")
	if err != nil || sent || again != id {
		t.Fatalf("retried send = %d, %v, %v; want %d, not sent", again, sent, err, id)
	}
	m, err := b.Message(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if m.Text != "Research the workspace." || m.FromSession != "" {
		t.Fatalf("message = %+v, want the person's brief", m)
	}
	var count int
	if err := b.db.QueryRow(`SELECT count(*) FROM messages WHERE text = ?`, "Research the workspace.").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("messages = %d, want 1", count)
	}
	if _, _, err := b.CreateKeyedGroup(ctx, "op\x00brief:lead", "Other", []string{chats[1].ID}, NoTurnBudget); err == nil {
		t.Fatal("an origin that sent a message also made a group")
	}
}
