package foundation

import "testing"

func TestDisplayErasurePhasesAreBoundedBeforeRawRows(t *testing.T) {
	s, c := newTestStore(t)
	enableTestDisplay(t, s)
	for i := 0; i < 129; i++ {
		appendDisplayFixture(t, s, c.ID, "agent", "Invented retained reply", nil)
	}
	count := func(table string) int {
		t.Helper()
		var n int
		if err := s.db.QueryRow("SELECT count(*) FROM "+table+" WHERE chat_id=?", c.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := s.beginChatDelete(t.Context(), c.ID, c.Generation); err != nil {
		t.Fatal(err)
	}
	for phase, table := range []string{"display_versions", "display_items"} {
		if count(table) != 129 {
			t.Fatalf("missing projected fixture rows in %s", table)
		}
		for _, want := range []int64{64, 64, 1, 0} {
			n, err := s.deleteChatBatch(t.Context(), c.ID, c.Generation, phase)
			if err != nil || n != want {
				t.Fatalf("%s batch=%d, want %d: %v", table, n, want, err)
			}
			if count("messages") != 129 {
				t.Fatal("derived erasure removed raw history")
			}
		}
		if count(table) != 0 {
			t.Fatalf("derived rows left in %s", table)
		}
	}
	if err := s.DeleteChat(t.Context(), c.ID, c.Generation); err != nil {
		t.Fatal(err)
	}
}
