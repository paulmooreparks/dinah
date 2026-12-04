package bus

import (
	"context"
	"path/filepath"
	"testing"
)

func TestAddressedWakePassivePostsSurviveRestartWithoutRinging(t *testing.T) {
	f := newAttentionFixture(t)
	ctx := context.Background()
	if _, _, err := f.b.MakeGroupTeam(ctx, f.group.Name, f.members[0].ID); err != nil {
		t.Fatal(err)
	}
	// Preserve engagement metadata without using it as wake authority.
	f.person(t, f.members[1].ID)
	for _, member := range f.members {
		if _, _, err := f.b.Deliver(ctx, member.ID, "UserPromptSubmit"); err != nil {
			t.Fatal(err)
		}
	}
	posts := []Message{f.person(t)}
	agent, err := f.b.Send(ctx, Sender{Session: &f.members[2]}, "#"+f.group.Name, "invented unaddressed agent post", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	posts = append(posts, agent)
	for _, m := range posts {
		if len(m.Mentioned) != 0 || m.Reach == nil || m.Reach.Reason != "passive" || len(m.Reach.Reach) != 0 {
			t.Fatal("implicit action routing survived", m)
		}
	}
	var path string
	if err = f.b.db.QueryRow("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&path); err != nil {
		t.Fatal(err)
	}
	f.b.Close()
	f.b, err = OpenAt(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	defer f.b.Close()
	wakes, err := f.b.Waking(ctx)
	if err != nil || len(wakes) != 0 {
		t.Fatal("passive traffic woke a closed chat", wakes, err)
	}
	for _, member := range f.members {
		if n, _, e := f.b.Doorbell(ctx, member.ID); e != nil || n != 0 {
			t.Fatal(n, e)
		}
		if n, e := f.b.Asking(ctx, member.ID); e != nil || n != 0 {
			t.Fatal(n, e)
		}
		if ms, _, e := f.b.Deliver(ctx, member.ID, DoorbellTurn); e != nil || len(ms) != 0 {
			t.Fatal("stale ring promoted notice", ms, e)
		}
		if ms, block, e := f.b.Deliver(ctx, member.ID, "Stop"); e != nil || len(ms) != 0 || block {
			t.Fatal("notice extended turn", ms, block, e)
		}
		ms, _, e := f.b.Deliver(ctx, member.ID, "UserPromptSubmit")
		if e != nil {
			t.Fatal(e)
		}
		seen := map[int64]bool{}
		for _, m := range ms {
			seen[m.ID] = true
			if !m.Notice || m.Asked || m.Held {
				t.Fatal("passive classification changed", m)
			}
		}
		if !seen[posts[0].ID] || (member.ID != f.members[2].ID && !seen[posts[1].ID]) {
			t.Fatal("notice lost", member.ID, seen)
		}
	}
}

func TestAddressedWakeDemotesStoredImplicitReachButKeepsExplicit(t *testing.T) {
	for _, reason := range []string{"engaged", "lead", "everyone"} {
		t.Run(reason, func(t *testing.T) {
			f := newAttentionFixture(t)
			ctx := context.Background()
			target := f.members[0]
			old := f.person(t, target.ID)
			if _, err := f.b.db.Exec("UPDATE messages SET attention_reason=? WHERE id=?", reason, old.ID); err != nil {
				t.Fatal(err)
			}
			if n, _, err := f.b.Doorbell(ctx, target.ID); err != nil || n != 0 {
				t.Fatal("legacy implicit reach rang", n, err)
			}
			if wakes, err := f.b.Waking(ctx); err != nil || len(wakes) != 0 {
				t.Fatal(wakes, err)
			}
			explicit := f.person(t, target.ID)
			ms, _, err := f.b.Deliver(ctx, target.ID, DoorbellTurn)
			if err != nil {
				t.Fatal(err)
			}
			seen := map[int64]Message{}
			for _, m := range ms {
				seen[m.ID] = m
			}
			if !seen[old.ID].Notice || seen[old.ID].Asked || seen[explicit.ID].Notice || !seen[explicit.ID].Asked {
				t.Fatal("mixed queue lost classification", seen)
			}
			if ms, _, err = f.b.Deliver(ctx, target.ID, "UserPromptSubmit"); err != nil || len(ms) != 0 {
				t.Fatal("duplicate mixed delivery", ms, err)
			}
		})
	}
}

func TestAddressedWakePassiveAudienceIsLeadOnlyAndTransactional(t *testing.T) {
	f := newAttentionFixture(t)
	ctx := context.Background()
	m, err := f.b.SendPassiveToRecipients(ctx, Sender{}, "#"+f.group.Name, "invented automatic copy", []string{f.members[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Mentioned) != 0 {
		t.Fatal("audience became action", m)
	}
	if n, _, err := f.b.Doorbell(ctx, f.members[0].ID); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	for i, member := range f.members {
		ms, _, err := f.b.Deliver(ctx, member.ID, "UserPromptSubmit")
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if len(ms) != 1 || ms[0].ID != m.ID || !ms[0].Notice {
				t.Fatal(ms)
			}
		} else {
			if len(ms) != 0 {
				t.Fatal("copy reached another member", ms)
			}
		}
	}
	if ms, err := f.b.RoomMessages(ctx, f.group.Name, 20); err != nil || len(ms) == 0 {
		t.Fatal("copy not retained in history", err)
	}
	before, _ := f.b.ChangeCounter(ctx)
	if _, err = f.b.SendPassiveToRecipients(ctx, Sender{}, "#"+f.group.Name, "must refuse", []string{"missing member"}); err == nil {
		t.Fatal("invalid audience accepted")
	}
	after, _ := f.b.ChangeCounter(ctx)
	if before != after {
		t.Fatal("invalid audience committed")
	}
}

func TestAddressedWakeDirectAndExplicitEveryoneIgnoreInheritedHops(t *testing.T) {
	f := newAttentionFixture(t)
	ctx := context.Background()
	source, target := f.members[0], f.members[1]
	if _, err := f.b.db.Exec("UPDATE sessions SET hops=100000 WHERE id=?", source.ID); err != nil {
		t.Fatal(err)
	}
	m, err := f.b.Send(ctx, Sender{Session: &source}, target.ID, "invented direct action", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n, _, err := f.b.Doorbell(ctx, target.ID); err != nil || n != 1 {
		t.Fatal("direct action was suppressed", n, err)
	}
	if holds, err := f.b.HopLimitedRecipients(ctx, m.ID); err != nil || len(holds) != 0 {
		t.Fatal(holds, err)
	}
	wakes, err := f.b.Waking(ctx)
	if err != nil || len(wakes) != 1 || wakes[0].Session != target.ID {
		t.Fatal(wakes, err)
	}
	if ms, _, err := f.b.Deliver(ctx, target.ID, DoorbellTurn); err != nil || len(ms) != 1 || !ms[0].Asked {
		t.Fatal(ms, err)
	}
	if _, err = f.b.SendMentioning(ctx, Sender{Session: &source}, "#"+f.group.Name, "invented explicit all-member action", nil, 0, []string{Everyone}); err != nil {
		t.Fatal(err)
	}
	wakes, err = f.b.Waking(ctx)
	if err != nil || len(wakes) != len(f.members)-1 {
		t.Fatal("explicit everyone lost closed recipients", wakes, err)
	}
}

func TestAddressedWakePassiveTrafficCannotReleaseSpentBudget(t *testing.T) {
	g := newBudgetGroup(t)
	g.budget(1)
	g.say(&g.a, "first request", g.c.ID)
	g.take(g.c, DoorbellTurn)
	g.say(&g.a, "held explicit request", g.c.ID)
	g.say(nil, "passive person notice")
	if _, err := g.b.SendPassiveToRecipients(context.Background(), Sender{}, "#"+g.name, "passive automatic copy", []string{g.a.ID}); err != nil {
		t.Fatal(err)
	}
	if g.room().Used != 1 || g.rings(g.c) != 0 || g.wakes(g.c) {
		t.Fatal("passive traffic indirectly woke a budget-held chat")
	}
	g.say(nil, "explicit permission to continue", g.c.ID)
	if g.room().Used != 0 || g.rings(g.c) != 2 {
		t.Fatal("explicit person request failed to release the hold")
	}
}
