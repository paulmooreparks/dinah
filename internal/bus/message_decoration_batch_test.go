package bus

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

type countedDecorationReader struct {
	db      *sql.DB
	queries []string
	maxArgs int
}

func (r *countedDecorationReader) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	r.queries = append(r.queries, q)
	if len(args) > r.maxArgs {
		r.maxArgs = len(args)
	}
	return r.db.QueryContext(ctx, q, args...)
}

func TestMessageDecorationBatchesSelectedIDs(t *testing.T) {
	b, root := open(t)
	ctx := context.Background()
	ws := workspace(t, root, "invented")
	member, err := b.RegisterSession(ctx, "invented-member", ws, "Member")
	if err != nil {
		t.Fatal(err)
	}
	const count = 300
	messages := make([]Message, count)
	err = b.tx(ctx, func(tx *sql.Tx) error {
		for i := range messages {
			id := int64(i + 1)
			messages[i] = Message{ID: id, mentions: member.ID + ",paul," + member.ID, RelayLead: member.ID}
			if _, err := tx.Exec(`INSERT INTO messages(id,created_at,kind,from_name,to_label,text) VALUES(?, '2026-11-30','text','Invented','Invented','original')`, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO message_presentation(message_id,shown_text,references_json) VALUES(?,?,?)`, id, fmt.Sprint("Shown ", id), `[{"kind":"chat","name":"Member","token":"@Member"}]`); err != nil {
				return err
			}
			for _, index := range []int{2, 1} {
				if _, err := tx.Exec(`INSERT INTO attachments(message_id,idx,path,rel,sha256,size) VALUES(?,?,?,?,?,?)`, id, index, "C:/invented/file", fmt.Sprint("part-", index), "invented-hash", 123); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reader := &countedDecorationReader{db: b.db}
	if err := decorateMessages(ctx, reader, messages); err != nil {
		t.Fatal(err)
	}
	if len(reader.queries) > 11 || reader.maxArgs > 64 {
		t.Fatalf("decoration used %d queries, max %d parameters", len(reader.queries), reader.maxArgs)
	}
	for _, m := range messages {
		if m.ShownText == nil || *m.ShownText != fmt.Sprint("Shown ", m.ID) || len(m.References) != 1 || len(m.Attachments) != 2 || m.Attachments[0].Index != 1 || m.Attachments[1].Index != 2 || len(m.Mentioned) != 3 || m.Mentioned[0].Key != member.ID || m.Mentioned[2].Key != member.ID || m.RelayLeadTitle == "" {
			t.Fatalf("wrong decoration for message %d: %+v", m.ID, m)
		}
	}
	for _, q := range reader.queries {
		if (strings.Contains(q, "FROM attachments") || strings.Contains(q, "FROM message_presentation")) && !strings.Contains(q, " IN (") {
			t.Fatalf("decoration did not scope query: %s", q)
		}
	}
	// Unrelated history cannot add decoration queries or force a table scan.
	err = b.tx(ctx, func(tx *sql.Tx) error {
		for i := 1000; i < 2000; i++ {
			if _, err := tx.Exec(`INSERT INTO messages(id,created_at,kind,from_name,to_label,text) VALUES(?,'2026-11-30','text','Invented','Invented','Unrelated')`, i); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO attachments(message_id,idx,path,rel,sha256,size) VALUES(?,1,'invented','invented','invented',1)`, i); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range messages {
		messages[i].Attachments = nil
	}
	again := &countedDecorationReader{db: b.db}
	if err := decorateMessages(ctx, again, messages); err != nil {
		t.Fatal(err)
	}
	if len(again.queries) != len(reader.queries) {
		t.Fatal("query count grew with unrelated history")
	}
	for _, q := range again.queries {
		if !strings.Contains(q, "FROM attachments") && !strings.Contains(q, "FROM message_presentation") {
			continue
		}
		args := make([]any, strings.Count(q, "?"))
		for i := range args {
			args[i] = i + 1
		}
		rows, err := b.db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+q, args...)
		if err != nil {
			t.Fatal(err)
		}
		searched := false
		for rows.Next() {
			var a, c, d int
			var detail string
			if err := rows.Scan(&a, &c, &d, &detail); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(detail, "SCAN attachments") || strings.Contains(detail, "SCAN message_presentation") {
				t.Fatal(detail)
			}
			searched = searched || strings.Contains(detail, "SEARCH")
		}
		err = rows.Err()
		rows.Close()
		if err != nil || !searched {
			t.Fatal("decoration did not use selected-ID index", err)
		}
	}
}
