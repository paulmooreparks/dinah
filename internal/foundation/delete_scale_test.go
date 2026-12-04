//go:build foundationfixtures

package foundation

import (
	"fmt"
	"io"
	"runtime"
	"testing"
	"time"
)

func TestDeleteEightyThousandMessagesAndGiantField(t *testing.T) {
	s, c := newTestStore(t)
	ctx := t.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO messages(chat_id,seq,session_id,event_id,role,kind,time,metadata,complete,text_bytes) VALUES(?,?,'session-one',?,'agent','text','2026-12-02T00:00:00Z',X'7B7D',1,0)")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 80000; i++ {
		if _, err = stmt.ExecContext(ctx, c.ID, i, fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	stmt.Close()
	if _, err = tx.ExecContext(ctx, "UPDATE chats SET next_seq=80001 WHERE id=?", c.ID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	key, _, err := s.StartMessage(ctx, MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "giant", Role: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AppendToMessage(ctx, key, "text", io.LimitReader(repeatDeletionByte{}, 32<<20)); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	if err = s.DeleteChat(ctx, c.ID, c.Generation); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	var messages int
	if err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM messages WHERE chat_id=?", c.ID).Scan(&messages); err != nil || messages != 0 {
		t.Fatal(messages, err)
	}
	t.Logf("messageCount=80001 giantBytes=%d deleteElapsed=%s goTotalAlloc=%d", 32<<20, time.Since(started), after.TotalAlloc-before.TotalAlloc)
}
