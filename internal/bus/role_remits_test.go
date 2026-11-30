package bus

import (
	"context"
	"strings"
	"sync"
	"testing"
)

func TestRoleRemitRootAndOwnTree(t *testing.T) {
	b, _, lead, member, sibling, outside := teamBus(t)
	ctx := context.Background()
	if _, err := b.SetLead(ctx, member.ID, lead.ID); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{lead.ID, member.ID} {
		if err := b.SetRoleRemit(ctx, lead.ID, target, "  Explicit 界 remit\n"); err != nil {
			t.Fatal(err)
		}
		if got, err := b.Remit(ctx, target); err != nil || got != "  Explicit 界 remit\n" {
			t.Fatalf("stored %q: %v", got, err)
		}
	}
	for _, pair := range [][2]string{{lead.ID, outside.ID}, {member.ID, lead.ID}, {member.ID, sibling.ID}} {
		if err := b.SetRoleRemit(ctx, pair[0], pair[1], "forbidden"); err == nil {
			t.Fatalf("accepted foreign write %v", pair)
		}
	}
	for _, value := range []string{"", " \t\n", strings.Repeat("界", 32769), string([]byte{255})} {
		if err := b.SetRoleRemit(ctx, lead.ID, lead.ID, value); err == nil {
			t.Fatal("accepted invalid remit")
		}
	}
	if err := b.SetRoleRemit(ctx, lead.ID, lead.ID, strings.Repeat("界", 32768)); err != nil {
		t.Fatal(err)
	}
}

func TestRoleRemitConcurrentLastCommitWins(t *testing.T) {
	b, _, lead, _, _, _ := teamBus(t)
	if _, err := b.db.Exec(`CREATE TABLE remit_commits (sequence INTEGER PRIMARY KEY, text TEXT); CREATE TRIGGER audit_remit_insert AFTER INSERT ON team_role_remits BEGIN INSERT INTO remit_commits(text) VALUES(NEW.remit); END; CREATE TRIGGER audit_remit_update AFTER UPDATE ON team_role_remits BEGIN INSERT INTO remit_commits(text) VALUES(NEW.remit); END;`); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, text := range []string{"first contender", "second contender"} {
		wg.Add(1)
		go func() { defer wg.Done(); <-start; errs <- b.SetRoleRemit(context.Background(), lead.ID, lead.ID, text) }()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var last string
	if err := b.db.QueryRow(`SELECT text FROM remit_commits ORDER BY sequence DESC LIMIT 1`).Scan(&last); err != nil {
		t.Fatal(err)
	}
	got, err := b.Remit(context.Background(), lead.ID)
	if err != nil || got != last {
		t.Fatalf("stored %q, last committed %q: %v", got, last, err)
	}
}

func TestRoleRemitLegacyMigrationAndWrites(t *testing.T) {
	b, _, lead, member, _, _ := teamBus(t)
	ctx := context.Background()
	if _, err := b.SetLeadWithRemit(ctx, member.ID, lead.ID, "original explicit"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.db.Exec(`DROP TRIGGER keep_inserted_role_remit; DROP TRIGGER keep_updated_role_remit; DROP TABLE team_role_remits`); err != nil {
		t.Fatal(err)
	}
	if err := migrateRoleRemits(b.db); err != nil {
		t.Fatal(err)
	}
	if got, err := b.Remit(ctx, member.ID); err != nil || got != "original explicit" {
		t.Fatalf("migration %q: %v", got, err)
	}
	if _, err := b.db.Exec(`UPDATE team_members SET remit='legacy revised' WHERE member=?`, member.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.db.Exec(`UPDATE team_members SET remit='' WHERE member=?`, member.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := b.Remit(ctx, member.ID); err != nil || got != "legacy revised" {
		t.Fatalf("legacy update %q: %v", got, err)
	}
}

func TestRoleRemitPromotionKeepsEachRolesOwnText(t *testing.T) {
	b, _, lead, member, _, outside := teamBus(t)
	ctx := context.Background()
	group, err := b.SetLeadWithRemit(ctx, member.ID, lead.ID, "member remit")
	if err != nil {
		t.Fatal(err)
	}
	if err = b.SetRoleRemit(ctx, lead.ID, lead.ID, "root remit"); err != nil {
		t.Fatal(err)
	}
	if err = b.ReplaceTeamLead(ctx, group, lead.ID, member.ID); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{lead.ID: "root remit", member.ID: "member remit"} {
		if got, err := b.Remit(ctx, id); err != nil || got != want {
			t.Fatalf("role %s got %q, want %q: %v", id, got, want, err)
		}
	}
	if _, err = b.SetLead(ctx, lead.ID, outside.ID); err != nil {
		t.Fatal(err)
	}
	if err = b.SetRetired(ctx, lead.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, err := b.Remit(ctx, lead.ID); err != nil || got != "root remit" {
		t.Fatalf("reparent/retire %q: %v", got, err)
	}
	if _, err = b.db.Exec(`UPDATE sessions SET removed_at='removed' WHERE id=?`, lead.ID); err != nil {
		t.Fatal(err)
	}
	if err = b.SetRoleRemit(ctx, lead.ID, lead.ID, "removed edit"); err == nil {
		t.Fatal("removed edit succeeded")
	}
	if _, err = b.db.Exec(`UPDATE sessions SET removed_at=NULL WHERE id=?`, lead.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := b.Remit(ctx, lead.ID); err != nil || got != "root remit" {
		t.Fatalf("restore %q: %v", got, err)
	}
}

func TestRoleRemitCycleRefusesWithoutChangingText(t *testing.T) {
	b, _, lead, member, _, _ := teamBus(t)
	ctx := context.Background()
	if _, err := b.SetLeadWithRemit(ctx, member.ID, lead.ID, "unchanged"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.db.Exec(`INSERT INTO team_members(member,lead,since) VALUES(?,?,'invented')`, lead.ID, member.ID); err != nil {
		t.Fatal(err)
	}
	if err := b.SetRoleRemit(ctx, lead.ID, member.ID, "wrong"); err == nil {
		t.Fatal("cycle accepted")
	}
	if got, err := b.Remit(ctx, member.ID); err != nil || got != "unchanged" {
		t.Fatalf("cycle changed text %q: %v", got, err)
	}
}

func TestRoleRemitRootMetadataIsBounded(t *testing.T) {
	b, _, lead, _, _, outside := teamBus(t)
	ctx := context.Background()
	if err := b.SetRoleRemit(ctx, lead.ID, lead.ID, "explicit root"); err != nil {
		t.Fatal(err)
	}
	view, err := b.TemplatePreparationMetadata(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range view.RoleRemits {
		if r.Session == lead.ID && r.Remit == "explicit root" {
			found = true
		}
	}
	if !found {
		t.Fatal("root remit absent from snapshot")
	}
	if _, err = b.SetLead(ctx, lead.ID, outside.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = b.db.Exec(`UPDATE sessions SET removed_at='removed' WHERE id=?`, outside.ID); err != nil {
		t.Fatal(err)
	}
	view, err = b.TemplatePreparationMetadata(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, r := range view.RoleRemits {
		if r.Session == lead.ID && r.Remit == "explicit root" {
			found = true
		}
	}
	if !found {
		t.Fatal("removed parent hid the role's own stored remit")
	}
	if _, err = b.db.Exec(`UPDATE team_role_remits SET remit=? WHERE session=?`, strings.Repeat("x", 16<<20), lead.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = b.TemplatePreparationMetadata(ctx); err != ErrPreparationMetadataLimit {
		t.Fatalf("oversized root remit: %v", err)
	}
}

func TestRoleRemitWriteFailureRollsBackBothCopies(t *testing.T) {
	b, _, lead, member, _, _ := teamBus(t)
	ctx := context.Background()
	if _, err := b.SetLeadWithRemit(ctx, member.ID, lead.ID, "before"); err != nil {
		t.Fatal(err)
	}
	before, err := b.ChangeCounter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.db.Exec(`CREATE TRIGGER refuse_remit BEFORE UPDATE OF remit ON team_members BEGIN SELECT RAISE(ABORT,'invented failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err = b.SetRoleRemit(ctx, lead.ID, member.ID, "after"); err == nil {
		t.Fatal("injected failure succeeded")
	}
	got, err := b.Remit(ctx, member.ID)
	if err != nil || got != "before" {
		t.Fatalf("canonical escaped rollback %q: %v", got, err)
	}
	var legacy string
	if err = b.db.QueryRow(`SELECT remit FROM team_members WHERE member=?`, member.ID).Scan(&legacy); err != nil || legacy != "before" {
		t.Fatalf("legacy escaped rollback %q: %v", legacy, err)
	}
	after, err := b.ChangeCounter(ctx)
	if err != nil || after != before {
		t.Fatalf("failure changed revision %d -> %d: %v", before, after, err)
	}
}

func TestRoleRemitRootMetadataByteEquality(t *testing.T) {
	b, root := open(t)
	ctx := context.Background()
	s, err := b.RegisterSession(ctx, "root-remit", workspace(t, root, "invented"), "Root")
	if err != nil {
		t.Fatal(err)
	}
	if err = b.SetRoleRemit(ctx, s.ID, s.ID, "initial"); err != nil {
		t.Fatal(err)
	}
	view, err := b.TemplatePreparationMetadata(ctx)
	if err != nil || len(view.Sessions) != 1 {
		t.Fatalf("snapshot: %v", err)
	}
	s = view.Sessions[0]
	var label string
	if err = b.db.QueryRow(`SELECT label FROM workspaces WHERE key=?`, s.Workspace).Scan(&label); err != nil {
		t.Fatal(err)
	}
	base := len(s.ID) + len(s.Workspace) + len(s.WorkspacePath) + len(s.WorkspaceName) + len(label) + len(s.Title) + len(s.StartedAt) + len(s.LastSeen) + len(s.ID)
	text := strings.Repeat("x", (16<<20)-base)
	if _, err = b.db.Exec(`UPDATE team_role_remits SET remit=? WHERE session=?`, text, s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = b.TemplatePreparationMetadata(ctx); err != nil {
		t.Fatalf("root equality refused: %v", err)
	}
	if _, err = b.db.Exec(`UPDATE team_role_remits SET remit=remit||'x' WHERE session=?`, s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = b.TemplatePreparationMetadata(ctx); err != ErrPreparationMetadataLimit {
		t.Fatalf("root one-byte overflow accepted: %v", err)
	}
}

func TestRoleRemitSurvivesMembershipRemoval(t *testing.T) {
	b, _, lead, member, _, _ := teamBus(t)
	ctx := context.Background()
	if _, err := b.SetLeadWithRemit(ctx, member.ID, lead.ID, "member purpose"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.db.Exec(`DELETE FROM team_members WHERE member=?`, member.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := b.Remit(ctx, member.ID); err != nil || got != "member purpose" {
		t.Fatalf("lost remit %q: %v", got, err)
	}
	if _, err := b.db.Exec(`DELETE FROM sessions WHERE id=?`, member.ID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := b.db.QueryRow(`SELECT count(*) FROM team_role_remits WHERE session=?`, member.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("hard deletion retained remit %d: %v", count, err)
	}
}
