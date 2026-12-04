package foundation

import (
	"context"
	"database/sql"
)

// initializeDisplaySchema participates in the owner's format transaction.
// It creates empty derived indexes; raw history is rebuilt by the owned worker.
func initializeDisplaySchema(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, displaySchema)
	return err
}

const displaySchema = `
CREATE TABLE IF NOT EXISTS display_state(
 chat_id TEXT PRIMARY KEY REFERENCES chats(id) ON DELETE CASCADE,
 through_seq INTEGER NOT NULL DEFAULT 0, pending INTEGER NOT NULL DEFAULT 1,
 priority INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS display_pending ON display_state(pending,error,priority DESC,chat_id);
CREATE TABLE IF NOT EXISTS display_items(
 chat_id TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
 item_seq INTEGER NOT NULL, identity TEXT NOT NULL,
 PRIMARY KEY(chat_id,item_seq), UNIQUE(chat_id,identity));
CREATE TABLE IF NOT EXISTS display_versions(
 chat_id TEXT NOT NULL, source_seq INTEGER NOT NULL, item_seq INTEGER NOT NULL,
 session_id TEXT NOT NULL, role TEXT NOT NULL, kind TEXT NOT NULL, time TEXT NOT NULL,
 metadata BLOB NOT NULL, base_seq INTEGER NOT NULL, text_bytes INTEGER NOT NULL,
 body_offset INTEGER NOT NULL, output_start INTEGER NOT NULL, output_end INTEGER NOT NULL,
 separator INTEGER NOT NULL, include_body INTEGER NOT NULL, terminal INTEGER NOT NULL,
 title TEXT NOT NULL, status TEXT NOT NULL, command TEXT NOT NULL, tool_id TEXT NOT NULL,
 PRIMARY KEY(chat_id,source_seq),
 FOREIGN KEY(chat_id,source_seq) REFERENCES messages(chat_id,seq) ON DELETE CASCADE,
 FOREIGN KEY(chat_id,item_seq) REFERENCES display_items(chat_id,item_seq) ON DELETE CASCADE);
CREATE INDEX IF NOT EXISTS display_item_versions ON display_versions(chat_id,item_seq,source_seq DESC);
CREATE INDEX IF NOT EXISTS display_output ON display_versions(chat_id,item_seq,base_seq,output_start,source_seq) WHERE include_body=1;
`

// The erasure owner prepends these phases before raw-message deletion.
// Explicit batches avoid a chat-row cascade doing unbounded index cleanup.
var displayDeleteStatements = []string{
	`DELETE FROM display_versions WHERE (chat_id,source_seq) IN (SELECT chat_id,source_seq FROM display_versions WHERE chat_id=? ORDER BY source_seq LIMIT 64)`,
	`DELETE FROM display_items WHERE (chat_id,item_seq) IN (SELECT chat_id,item_seq FROM display_items WHERE chat_id=? ORDER BY item_seq LIMIT 64)`,
}
