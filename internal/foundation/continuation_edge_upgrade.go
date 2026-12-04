package foundation

import (
	"context"
	"database/sql"
	"errors"
)

func historicalEdgesNeedUpgrade(ctx context.Context, q historySegmentQueryer) (bool, error) {
	rows, err := q.QueryContext(ctx, "PRAGMA table_info(workspace_continuations)")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	count, sourcePK, destinationPK := 0, 0, 0
	for rows.Next() {
		var cid, required, primary int
		var name, kind string
		var fallback any
		if err = rows.Scan(&cid, &name, &kind, &required, &fallback, &primary); err != nil {
			return false, err
		}
		count++
		if name == "source" {
			sourcePK = primary
		}
		if name == "destination" {
			destinationPK = primary
		}
	}
	if err = rows.Err(); err != nil {
		return false, err
	}
	if count == 0 || sourcePK == 0 && destinationPK == 1 {
		return false, nil
	}
	if sourcePK == 1 && destinationPK == 0 {
		return true, nil
	}
	return false, ErrProfileFormat
}

// Only UpgradeOffline calls this conversion. Old edges remain authoritative
// until the final table swap; each committed copy batch holds <=32 records.
// afterBatch is package-local fault injection and is nil in production.
func upgradeHistoricalEdges(ctx context.Context, db *sql.DB, afterBatch func()) error {
	old, err := historicalEdgesNeedUpgrade(ctx, db)
	if err != nil || !old {
		return err
	}
	var emptyDestination bool
	if err = db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM workspace_continuations WHERE destination='')").Scan(&emptyDestination); err != nil {
		return err
	}
	if emptyDestination {
		return ErrProfileFormat
	}
	for {
		done, err := historicalEdgeUpgradeBatch(ctx, db)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
		if afterBatch != nil {
			afterBatch()
		}
	}
}

func historicalEdgeUpgradeBatch(ctx context.Context, db *sql.DB) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS continuation_edge_upgrade(id INTEGER PRIMARY KEY CHECK(id=1),after_destination TEXT NOT NULL); INSERT OR IGNORE INTO continuation_edge_upgrade(id,after_destination) VALUES(1,''); CREATE TABLE IF NOT EXISTS workspace_continuations_v5_edges(source TEXT NOT NULL REFERENCES chats(id),destination TEXT NOT NULL PRIMARY KEY REFERENCES chats(id),through_seq INTEGER NOT NULL CHECK(through_seq>=0));`); err != nil {
		return false, err
	}
	var after string
	if err = tx.QueryRowContext(ctx, "SELECT after_destination FROM continuation_edge_upgrade WHERE id=1").Scan(&after); err != nil {
		return false, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT CASE WHEN length(CAST(source AS BLOB))<=1024 THEN source END,CASE WHEN length(CAST(destination AS BLOB))<=1024 THEN destination END,through_seq FROM workspace_continuations WHERE destination>? ORDER BY destination LIMIT 32", after)
	if err != nil {
		return false, err
	}
	batch := []WorkspaceContinuationLink{}
	for rows.Next() {
		var edge WorkspaceContinuationLink
		if err = rows.Scan(&edge.Source, &edge.Destination, &edge.Through); err != nil {
			break
		}
		if edge.Source == "" || edge.Destination == "" || edge.Through < 0 {
			err = ErrProfileFormat
			break
		}
		batch = append(batch, edge)
	}
	if err = errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return false, err
	}
	if len(batch) == 0 {
		if _, err = tx.ExecContext(ctx, `DROP TABLE workspace_continuations; ALTER TABLE workspace_continuations_v5_edges RENAME TO workspace_continuations; CREATE INDEX continuation_source ON workspace_continuations(source,destination); DROP TABLE continuation_edge_upgrade;`); err != nil {
			return false, err
		}
		return true, tx.Commit()
	}
	for _, edge := range batch {
		if _, err = tx.ExecContext(ctx, "INSERT INTO workspace_continuations_v5_edges(source,destination,through_seq) VALUES(?,?,?)", edge.Source, edge.Destination, edge.Through); err != nil {
			return false, err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE continuation_edge_upgrade SET after_destination=? WHERE id=1", batch[len(batch)-1].Destination); err != nil {
		return false, err
	}
	return false, tx.Commit()
}
