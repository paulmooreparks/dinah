package foundation

import (
	"reflect"
	"sort"
	"testing"
)

func TestVisibleHistoryOwnersUsesOriginalSourceAndKeysetPages(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	want := []string{chats[0].ID, chats[1].ID, chats[2].ID}
	sort.Strings(want)
	var got []string
	after := ""
	for i := 0; i < 3; i++ {
		page, err := s.VisibleHistoryOwners(t.Context(), chats[0].ID, after, 1)
		if err != nil || len(page.Owners) != 1 || page.HasMore != (i < 2) {
			t.Fatal(page, err)
		}
		got = append(got, page.Owners...)
		after = page.After
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got, want)
	}
	if err := s.DeleteChat(t.Context(), chats[0].ID, 1); err != nil {
		t.Fatal(err)
	}
	page, err := s.VisibleHistoryOwners(t.Context(), chats[0].ID, "", 100)
	want = []string{chats[1].ID, chats[2].ID}
	sort.Strings(want)
	if err != nil || !reflect.DeepEqual(page.Owners, want) {
		t.Fatal(page, err)
	}
	if eligible, err := s.HistoryProjectionEligible(t.Context(), chats[0].ID); err != nil || !eligible {
		t.Fatal(eligible, err)
	}
}

func TestHistoryProjectionEligibilitySeparatesRetentionFromActiveOwners(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	// These visibility reservations model the atomic active-query exclusion
	// required of retaining/recycled/restoring phases. Actual bin lifecycle
	// tests remain separate; no bin implementation is implied by this fixture.
	if _, err := s.db.Exec("UPDATE chats SET visible=0 WHERE id IN (?,?)", chats[0].ID, chats[1].ID); err != nil {
		t.Fatal(err)
	}
	page, err := s.VisibleHistoryOwners(t.Context(), chats[0].ID, "", 100)
	if err != nil || !reflect.DeepEqual(page.Owners, []string{chats[2].ID}) {
		t.Fatal(page, err)
	}
	if _, err = s.db.Exec("UPDATE chats SET visible=0 WHERE id=?", chats[2].ID); err != nil {
		t.Fatal(err)
	}
	if eligible, e := s.HistoryProjectionEligible(t.Context(), chats[0].ID); e != nil || eligible {
		t.Fatal(eligible, e)
	}
	var references int
	if err = s.db.QueryRow("SELECT count(*) FROM chat_history_owners WHERE segment_chat=?", chats[0].ID).Scan(&references); err != nil || references != 2 {
		t.Fatal("eligibility altered retention", references, err)
	}
	if eligible, e := s.HistoryProjectionEligible(t.Context(), "missing"); e != nil || eligible {
		t.Fatal(eligible, e)
	}
}

func TestProjectionDemandCeilingTracksActiveOwnership(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	source := chats[0].ID
	// This metadata-only tail models source rows beyond an inherited fence.
	if _, err := s.db.Exec("UPDATE chats SET next_seq=8 WHERE id=?", source); err != nil {
		t.Fatal(err)
	}
	check := func(eligible bool, through int64) {
		t.Helper()
		demand, err := s.ProjectionDemand(t.Context(), source)
		if err != nil || demand.Eligible != eligible || demand.Through != through {
			t.Fatal(demand, err, eligible, through)
		}
	}
	check(true, 7)
	if _, err := s.db.Exec("UPDATE chats SET visible=0 WHERE id=?", source); err != nil {
		t.Fatal(err)
	}
	check(true, 1)
	if _, err := s.db.Exec("UPDATE chat_history_owners SET through_seq=3 WHERE owner_chat=? AND segment_chat=?", chats[2].ID, source); err != nil {
		t.Fatal(err)
	}
	check(true, 3)
	if _, err := s.db.Exec("UPDATE chats SET visible=0 WHERE id=?", chats[2].ID); err != nil {
		t.Fatal(err)
	}
	check(true, 1)
	if _, err := s.db.Exec("UPDATE chats SET visible=0 WHERE id=?", chats[1].ID); err != nil {
		t.Fatal(err)
	}
	check(false, 0)
	// Restore visibility renews self demand even though a projection may be paused.
	if _, err := s.db.Exec("UPDATE chats SET visible=1 WHERE id=?", source); err != nil {
		t.Fatal(err)
	}
	check(true, 7)
	if _, err := s.db.Exec("UPDATE chats SET reclaim_pending=1 WHERE id=?", source); err != nil {
		t.Fatal(err)
	}
	check(false, 0)
}

func TestProjectionDemandIncludesEmptyActiveSelf(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	source := chats[2].ID
	if _, err := s.db.Exec("UPDATE chats SET next_seq=1 WHERE id=?", source); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	demand, err := historyProjectionDemand(t.Context(), tx, source)
	if err != nil || !demand.Eligible || demand.Through != 0 {
		t.Fatal(demand, err)
	}
}
