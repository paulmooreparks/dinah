package bus

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestRestoredRecipientStaysOutsideGroupWarmingUntilNewDelivery(t *testing.T) {
	ctx := context.Background()
	b, root := open(t)
	cwd := workspace(t, root, "invented-workspace")
	sender, err := b.RegisterSession(ctx, WindowSessionPrefix+"warm-sender", cwd, "Invented sender")
	if err != nil {
		t.Fatal(err)
	}
	target, err := b.RegisterSession(ctx, WindowSessionPrefix+"warm-restored", cwd, "Invented restored")
	if err != nil {
		t.Fatal(err)
	}
	group, err := b.CreateGroup(ctx, Sender{Session: &sender}, "Invented active group", []string{target.Address()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Send(ctx, Sender{Session: &sender}, "#"+group.Name, "Invented retained group message", nil, 0); err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		members, e := b.GroupChats(ctx, time.Now().Add(-time.Hour))
		if e != nil {
			t.Fatal(e)
		}
		found := false
		for _, member := range members {
			found = found || member.Session == target.ID
		}
		if found != want {
			t.Fatal("restored dormant recipient appeared in group warming", found, want)
		}
	}
	check(true)
	if err = b.BinRecipient(ctx, target.ID); err != nil {
		t.Fatal(err)
	}
	check(false)
	if err = b.RestoreRecipient(ctx, target.ID); err != nil {
		t.Fatal(err)
	}
	restarted, err := OpenAt(filepath.Join(b.dir, "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { restarted.Close() })
	b = restarted
	check(false)
	if _, err = b.Send(ctx, Sender{Session: &sender}, target.Address(), "New addressed input", nil, 0); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err = b.BinRecipient(ctx, target.ID); err != nil {
		t.Fatal(err)
	}
	if err = b.RestoreRecipient(ctx, target.ID); err != nil {
		t.Fatal(err)
	}
	check(false)
	if _, err = b.RegisterSession(ctx, target.ID, cwd, target.Title); err != nil {
		t.Fatal(err)
	}
	check(true)
}
