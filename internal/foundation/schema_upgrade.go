package foundation

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"

	"studio/internal/statefile"
)

var ErrUpgradeRequired = errors.New("this profile requires the separately authorized offline foundation upgrade")

const retainedSchema = `
CREATE TABLE IF NOT EXISTS chat_history_owners(owner_chat TEXT NOT NULL REFERENCES chats(id),segment_chat TEXT NOT NULL REFERENCES chats(id),ordinal INTEGER NOT NULL CHECK(ordinal>=0 AND ordinal<99),through_seq INTEGER NOT NULL CHECK(through_seq>=0),CHECK(owner_chat<>segment_chat),PRIMARY KEY(owner_chat,segment_chat),UNIQUE(owner_chat,ordinal));
CREATE INDEX IF NOT EXISTS history_segment_owners ON chat_history_owners(segment_chat,owner_chat);
CREATE UNIQUE INDEX IF NOT EXISTS recipient_head ON chats(COALESCE(NULLIF(recipient,''),id)) WHERE visible=1 AND head=1 AND deleting=0;
CREATE INDEX IF NOT EXISTS pending_reclamation ON chats(reclaim_pending,id);
`

func applySchema5(ctx context.Context, db *sql.DB, version int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if version == 4 {
		// These are chat metadata defaults. No message table is read or rebuilt.
		for _, column := range []string{"visible INTEGER NOT NULL DEFAULT 1 CHECK(visible IN (0,1))", "head INTEGER NOT NULL DEFAULT 1 CHECK(head IN (0,1))", "recipient TEXT NOT NULL DEFAULT ''", "reclaim_pending INTEGER NOT NULL DEFAULT 0 CHECK(reclaim_pending IN (0,1))"} {
			if _, err = tx.ExecContext(ctx, "ALTER TABLE chats ADD COLUMN "+column); err != nil {
				return err
			}
		}
	}
	if _, err = tx.ExecContext(ctx, schema+retainedSchema+recycleSchema+recycleMetadataSchema+offlineImportSchema); err != nil {
		return err
	}
	if err = initializeRecycleHostSchema(ctx, tx); err != nil {
		return err
	}
	if err = initializeDisplaySchema(ctx, tx); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "PRAGMA user_version=5"); err != nil {
		return err
	}
	return tx.Commit()
}

// UpgradeOffline requires an operator-owned exclusion that has verified all
// profile users are closed and excludes concurrent launch for this procedure.
// A nil or failed exclusion refuses before changing the marker or database.
// Production rollout of this entry point remains separately gated.
func UpgradeOffline(ctx context.Context, root string, exclude func(context.Context) (func(), error)) error {
	if exclude == nil || !filepath.IsAbs(root) {
		return ErrInvalid
	}
	release, err := exclude(ctx)
	if err != nil {
		return err
	}
	if release == nil {
		return ErrInvalid
	}
	defer release()
	marker, err := profileVersion(root)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", filepath.ToSlash(filepath.Join(root, "foundation.db"))+"?_pragma=foreign_keys(1)&_pragma=synchronous(FULL)&_txlock=immediate")
	if err != nil {
		return err
	}
	defer db.Close()
	var version int
	if err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version != 4 && version != 5 {
		return ErrProfileFormat
	}
	if marker == 4 && version != 4 {
		return ErrProfileFormat
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if marker == 4 {
		if err = statefile.Write(filepath.Join(root, MarkerName), []byte("{\"format\":\"dinah-foundation\",\"version\":5}\n")); err != nil {
			return err
		}
	}
	if err = upgradeHistoricalEdges(ctx, db, nil); err != nil {
		return err
	}
	return applySchema5(ctx, db, version)
}
