package foundation

import "context"

type HistoricalContinuationChild struct {
	WorkspaceContinuationLink
	Visible      bool `json:"visible"`
	InRecycleBin bool `json:"inRecycleBin"`
}

type HistoricalContinuationPage struct {
	Children []HistoricalContinuationChild `json:"children"`
	After    string                        `json:"after"`
	HasMore  bool                          `json:"hasMore"`
}

// HistoricalContinuationChildren returns bounded metadata, never read/open
// authority over its destinations. The visible source must remain available.
func (s *Store) HistoricalContinuationChildren(ctx context.Context, source, after string, limit int) (HistoricalContinuationPage, error) {
	page := HistoricalContinuationPage{Children: []HistoricalContinuationChild{}}
	if source == "" || !small(source) || !small(after) || limit < 1 || limit > 100 {
		return page, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return page, err
	}
	defer tx.Rollback()
	if err = chatAvailable(ctx, tx, source); err != nil {
		return page, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT e.source,e.destination,e.through_seq,c.visible=1 AND c.deleting=0,EXISTS(SELECT 1 FROM chat_recycle r WHERE r.chat_id=c.id) FROM workspace_continuations e INDEXED BY continuation_source JOIN chats c ON c.id=e.destination WHERE e.source=? AND e.destination>? ORDER BY e.destination LIMIT ?`, source, after, limit+1)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var child HistoricalContinuationChild
		if err = rows.Scan(&child.Source, &child.Destination, &child.Through, &child.Visible, &child.InRecycleBin); err != nil {
			return page, err
		}
		if len(page.Children) == limit {
			page.HasMore = true
			break
		}
		page.Children = append(page.Children, child)
		page.After = child.Destination
	}
	return page, rows.Err()
}
