package foundation

import (
	"context"
	"database/sql"
	"errors"
)

type HistoryProjectionDemand struct {
	Eligible bool  `json:"eligible"`
	Through  int64 `json:"through,string"`
}

type historyDemandReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// ProjectionDemand returns active ownership demand without granting read access.
// The shared query also runs inside a projection batch's transaction so selection
// and batch revalidation use the same snapshot and ceiling.
func (s *Store) ProjectionDemand(ctx context.Context, source string) (HistoryProjectionDemand, error) {
	return historyProjectionDemand(ctx, s.db, source)
}

func historyProjectionDemand(ctx context.Context, db historyDemandReader, source string) (HistoryProjectionDemand, error) {
	var demand HistoryProjectionDemand
	if source == "" || !small(source) {
		return demand, ErrInvalid
	}
	var inherited sql.NullInt64
	var self bool
	var current int64
	err := db.QueryRowContext(ctx, `SELECT c.visible=1,c.next_seq-1,
(SELECT MAX(o.through_seq) FROM chat_history_owners o INDEXED BY history_segment_owners
 JOIN chats owner ON owner.id=o.owner_chat
 WHERE o.segment_chat=c.id AND owner.visible=1 AND owner.deleting=0)
FROM chats c WHERE c.id=? AND c.deleting=0 AND c.reclaim_pending=0`, source).Scan(&self, &current, &inherited)
	if errors.Is(err, sql.ErrNoRows) {
		return demand, nil
	}
	if err != nil {
		return demand, err
	}
	demand.Eligible = self || inherited.Valid
	if self {
		demand.Through = current
	}
	if inherited.Valid && inherited.Int64 > demand.Through {
		demand.Through = inherited.Int64
	}
	return demand, nil
}

type HistoryOwnerPage struct {
	Owners  []string `json:"owners"`
	After   string   `json:"after"`
	HasMore bool     `json:"hasMore"`
}

// VisibleHistoryOwners is a notification/derived-work query, never a runtime
// wake or a retention count. Recycling atomically clears owner visibility.
func (s *Store) VisibleHistoryOwners(ctx context.Context, source, after string, limit int) (HistoryOwnerPage, error) {
	page := HistoryOwnerPage{Owners: []string{}}
	if source == "" || !small(source) || !small(after) || limit < 1 || limit > 100 {
		return page, ErrInvalid
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, "SELECT 1 FROM chats WHERE id=? AND deleting=0", source).Scan(&exists); err != nil {
		return page, err
	}
	// Both branches are point/range searches; self cannot also be an inherited
	// owner because chat_history_owners forbids owner_chat == segment_chat.
	rows, err := s.db.QueryContext(ctx, `SELECT owner FROM (
SELECT id AS owner FROM chats WHERE id=? AND id>? AND visible=1 AND deleting=0
UNION ALL
SELECT o.owner_chat AS owner FROM chat_history_owners o INDEXED BY history_segment_owners JOIN chats c ON c.id=o.owner_chat WHERE o.segment_chat=? AND o.owner_chat>? AND c.visible=1 AND c.deleting=0
) ORDER BY owner LIMIT ?`, source, after, source, after, limit+1)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var owner string
		if err = rows.Scan(&owner); err != nil {
			return page, err
		}
		if len(page.Owners) == limit {
			page.HasMore = true
			break
		}
		page.Owners = append(page.Owners, owner)
		page.After = owner
	}
	return page, rows.Err()
}

// HistoryProjectionEligible permits source backfill only for an active owner.
// A hidden or recycled source may still supply a visible descendant's history.
func (s *Store) HistoryProjectionEligible(ctx context.Context, source string) (bool, error) {
	demand, err := s.ProjectionDemand(ctx, source)
	return demand.Eligible, err
}
