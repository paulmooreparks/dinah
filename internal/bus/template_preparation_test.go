package bus

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPreparationMetadataNeedsNoMessageTables(t *testing.T) {
	b, root := open(t)
	ctx := context.Background()
	path := workspace(t, root, "invented")
	lead, err := b.RegisterSession(ctx, "prep-lead", path, "Lead")
	if err != nil {
		t.Fatal(err)
	}
	member, err := b.RegisterSession(ctx, "prep-member", path, "Member")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.SetLeadWithRemit(ctx, member.ID, lead.ID, "Stored remit"); err != nil {
		t.Fatal(err)
	}
	if err = b.SetTeamAllowances(ctx, lead.ID, []TeamAllowance{{Provider: "invented", Unit: "private-unit", Allowance: 23}}); err != nil {
		t.Fatal(err)
	}
	// The fixture removes the history relation entirely. The
	// metadata query must still work and must retain ended, saved roles.
	if _, err = b.db.ExecContext(ctx, `UPDATE sessions SET ended_at='invented' WHERE id=?`, member.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = b.db.ExecContext(ctx, `ALTER TABLE messages RENAME TO history_not_available`); err != nil {
		t.Fatal(err)
	}
	got, err := b.TemplatePreparationMetadata(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sessions) != 2 || len(got.Members) != 1 || got.Members[0].Remit != "Stored remit" {
		t.Fatalf("metadata: %+v", got)
	}
	if len(got.Rooms) != 1 || got.Rooms[0].Budget != NoTurnBudget {
		t.Fatalf("group budget changed: %+v", got.Rooms)
	}
	if len(got.Allowances) != 1 || got.Allowances[0].Allowance != 23 {
		t.Fatalf("allowances: %+v", got.Allowances)
	}
}

func TestPreparationMetadataCollectionBoundary(t *testing.T) {
	b, _ := open(t)
	ctx := context.Background()
	_, err := b.db.ExecContext(ctx, `WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x<2000) INSERT INTO rooms(name,created_at,title) SELECT 'room-'||x,'invented','Invented' FROM n`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.TemplatePreparationMetadata(ctx); err != nil {
		t.Fatalf("equality refused: %v", err)
	}
	if _, err = b.db.ExecContext(ctx, `INSERT INTO rooms(name,created_at,title) VALUES('one-over','invented','Invented')`); err != nil {
		t.Fatal(err)
	}
	if _, err = b.TemplatePreparationMetadata(ctx); !errors.Is(err, ErrPreparationMetadataLimit) {
		t.Fatalf("row overflow: %v", err)
	}
}

func TestPreparationMetadataByteBoundaryAndNoWrites(t *testing.T) {
	b, _ := open(t)
	ctx := context.Background()
	title := strings.Repeat("x", (16<<20)-len("room"))
	if _, err := b.db.ExecContext(ctx, `INSERT INTO rooms(name,created_at,title) VALUES('room','invented',?)`, title); err != nil {
		t.Fatal(err)
	}
	before, err := b.ChangeCounter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.TemplatePreparationMetadata(ctx)
	if err != nil || len(got.Rooms) != 1 || got.Rooms[0].Title != title {
		t.Fatalf("byte equality: %v", err)
	}
	after, err := b.ChangeCounter(ctx)
	if err != nil || after != before {
		t.Fatal("metadata read changed bus")
	}
	if _, err = b.db.ExecContext(ctx, `UPDATE rooms SET title=title||'x' WHERE name='room'`); err != nil {
		t.Fatal(err)
	}
	if _, err = b.TemplatePreparationMetadata(ctx); !errors.Is(err, ErrPreparationMetadataLimit) {
		t.Fatalf("byte overflow: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = b.TemplatePreparationMetadata(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled read: %v", err)
	}
}
