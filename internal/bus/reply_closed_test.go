package bus

import (
	"context"
	"testing"
)

func TestReplyToEndedWindowSessionReachesOnlyThatChat(t *testing.T) {
	for _, mode := range []string{"reply", "thread", "restored"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			b, root := open(t)
			ws := workspace(t, root, "work")
			owner, err := b.RegisterSession(ctx, WindowSessionPrefix+"owner", ws, "Owner")
			if err != nil {
				t.Fatal(err)
			}
			peer, err := b.RegisterSession(ctx, WindowSessionPrefix+"peer", ws, "Peer")
			if err != nil {
				t.Fatal(err)
			}
			lead, err := b.RegisterSession(ctx, WindowSessionPrefix+"lead", workspace(t, root, "lead"), "Lead")
			if err != nil {
				t.Fatal(err)
			}
			original, err := b.Send(ctx, Sender{Session: &owner}, lead.Address(), "Ready for review", nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err = b.Deliver(ctx, lead.ID, "UserPromptSubmit"); err != nil {
				t.Fatal(err)
			}
			if err = b.EndSession(ctx, owner.ID); err != nil {
				t.Fatal(err)
			}
			if mode == "restored" {
				if err = b.BinRecipient(ctx, owner.ID); err != nil {
					t.Fatal(err)
				}
				if err = b.RestoreRecipient(ctx, owner.ID); err != nil {
					t.Fatal(err)
				}
			}
			var reply Message
			if mode == "thread" {
				reply, err = b.ReplyInThread(ctx, Sender{Session: &lead}, original.ID, "Please correct it")
			} else {
				reply, err = b.Send(ctx, Sender{Session: &lead}, "", "Please correct it", nil, original.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			var kind, target string
			if err = b.db.QueryRow(`SELECT to_kind, to_key FROM messages WHERE id=?`, reply.ID).Scan(&kind, &target); err != nil {
				t.Fatal(err)
			}
			if kind != "session" || target != owner.ID {
				t.Fatalf("reply routed to %s %s, want session %s", kind, target, owner.ID)
			}
			wakes, err := b.Waking(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(wakes) != 1 || wakes[0].Session != owner.ID {
				t.Fatalf("wake targets: %+v", wakes)
			}
			if got, _, err := b.Deliver(ctx, peer.ID, "UserPromptSubmit"); err != nil || len(got) != 0 {
				t.Fatalf("peer received reply: %+v %v", got, err)
			}
			if _, err = b.RegisterSession(ctx, owner.ID, ws, owner.Title); err != nil {
				t.Fatal(err)
			}
			got, _, err := b.Deliver(ctx, owner.ID, "UserPromptSubmit")
			if err != nil || len(got) != 1 || got[0].ID != reply.ID {
				t.Fatalf("reopened owner: %+v %v", got, err)
			}
		})
	}
}

func TestReplyFallsBackWhenSenderCannotReopen(t *testing.T) {
	for _, state := range []string{"external", "removed", "binned"} {
		t.Run(state, func(t *testing.T) {
			ctx := context.Background()
			b, root := open(t)
			ws := workspace(t, root, "work")
			id := WindowSessionPrefix + "owner"
			if state == "external" {
				id = "external-owner"
			}
			owner, err := b.RegisterSession(ctx, id, ws, "Owner")
			if err != nil {
				t.Fatal(err)
			}
			peer, err := b.RegisterSession(ctx, WindowSessionPrefix+"peer", ws, "Peer")
			if err != nil {
				t.Fatal(err)
			}
			original, err := b.Send(ctx, Sender{Session: &owner}, Human, "Ready for review", nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err = b.EndSession(ctx, owner.ID); err != nil {
				t.Fatal(err)
			}
			switch state {
			case "removed":
				err = b.RemoveRecipient(ctx, owner.ID)
			case "binned":
				err = b.BinRecipient(ctx, owner.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			reply, err := b.Send(ctx, Sender{}, "", "Please correct it", nil, original.ID)
			if err != nil {
				t.Fatal(err)
			}
			var kind, target string
			if err = b.db.QueryRow(`SELECT to_kind, to_key FROM messages WHERE id=?`, reply.ID).Scan(&kind, &target); err != nil {
				t.Fatal(err)
			}
			if kind != "workspace" || target != owner.Workspace {
				t.Fatalf("fallback routed to %s %s", kind, target)
			}
			got, _, err := b.Deliver(ctx, peer.ID, "UserPromptSubmit")
			if err != nil || len(got) != 1 || got[0].ID != reply.ID {
				t.Fatalf("workspace peer: %+v %v", got, err)
			}
			wakes, err := b.Waking(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range wakes {
				if w.Session == owner.ID {
					t.Fatal("unavailable owner was woken")
				}
			}
		})
	}
}
