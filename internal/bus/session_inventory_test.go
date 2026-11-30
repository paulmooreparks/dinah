package bus

import (
	"context"
	"testing"
)

func TestSessionInventoryMatchesIndividualMetadata(t *testing.T) {
	b, root := open(t)
	ctx := context.Background()
	ws := workspace(t, root, "invented")
	for _, id := range []string{"leader", "member", "removed"} {
		if _, err := b.RegisterSession(ctx, id, ws, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.db.Exec(`INSERT INTO team_members(member,lead,since,retired) VALUES('member','leader','2026-11-30',1),('removed','leader','2026-11-30',1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := b.db.Exec(`UPDATE sessions SET removed_at='2026-11-30' WHERE id='removed'`); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		rows, err := b.SessionInventory(ctx, []string{"leader", "member", "removed", "missing"})
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"leader", "member", "removed"} {
			session, err := b.Session(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			_, retired, err := b.LeadOf(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if rows[id].Title != session.Title || rows[id].Retired != retired {
				t.Fatal(id, rows[id], session, retired)
			}
		}
		if _, ok := rows["missing"]; ok {
			t.Fatal("invented missing identity")
		}
	}
	check()
	if _, err := b.db.Exec(`UPDATE sessions SET removed_at='2026-11-30' WHERE id='leader'`); err != nil {
		t.Fatal(err)
	}
	check()
}
