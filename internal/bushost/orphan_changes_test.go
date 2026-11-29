package bushost

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOrphanSweepUsesBusChanges(t *testing.T) {
	ctx := context.Background()
	o := testOptions(t)
	var errors []string
	o.Log = func(level, format string, args ...any) {
		if level == "error" {
			errors = append(errors, format)
		}
	}
	s := New(o)
	defer s.CloseHandle()
	b, err := s.Bus()
	if err != nil {
		t.Fatal(err)
	}
	s.WithdrawOrphans(ctx, b)
	if len(errors) != 0 {
		t.Fatal(errors)
	}
	// Make an attempted rescan observable without a production test hook.
	// DDL does not change the bus's application change counter.
	probe, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(o.State, "bus.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer probe.Close()
	if _, err := probe.Exec(`ALTER TABLE messages RENAME TO fixture_hidden_messages`); err != nil {
		t.Fatal(err)
	}
	s.WithdrawOrphans(ctx, b)
	if _, err := probe.Exec(`ALTER TABLE fixture_hidden_messages RENAME TO messages`); err != nil {
		t.Fatal(err)
	}
	if len(errors) != 0 {
		t.Fatal("unchanged bus rescanned questions", errors)
	}
	from, err := b.RegisterSession(ctx, "from", o.State, "From")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.RegisterSession(ctx, "to", o.State, "To"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Ask(ctx, from, "to", "Invented orphan"); err != nil {
		t.Fatal(err)
	}
	s.WithdrawOrphans(ctx, b)
	if waiting, err := b.WaitingQuestions(ctx); err != nil || len(waiting) != 0 {
		t.Fatal("changed bus did not withdraw orphan", waiting, err)
	}
}
