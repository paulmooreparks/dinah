package foundation

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
)

// CleanupHistoryEmpty distinguishes a known empty local history from missing
// evidence without scanning messages. Nonempty or inherited history remains
// unknown to this metadata-only listing.
func (s *Store) CleanupHistoryEmpty(ctx context.Context, id, token string) (empty bool, err error) {
	query := `SELECT next_seq=1 AND NOT EXISTS(SELECT 1 FROM imported_unavailable_history WHERE chat_id=chats.id) AND NOT EXISTS(SELECT 1 FROM chat_history_owners WHERE owner_chat=chats.id) FROM chats WHERE id=?`
	if token != "" {
		err = s.withRetainedRead(ctx, id, token, func(tx *sql.Tx) error { return tx.QueryRowContext(ctx, query, id).Scan(&empty) })
	} else {
		if err = chatAvailable(ctx, s.db, id); err == nil {
			err = s.db.QueryRowContext(ctx, query, id).Scan(&empty)
		}
	}
	return empty, err
}

const recycleMetadataSchema = `
CREATE TABLE IF NOT EXISTS provider_attachment_order(session_id TEXT PRIMARY KEY REFERENCES provider_sessions(id),chat_id TEXT NOT NULL REFERENCES chats(id),ordinal INTEGER NOT NULL CHECK(ordinal>0),UNIQUE(chat_id,ordinal));
CREATE TRIGGER IF NOT EXISTS record_provider_attachment_order AFTER INSERT ON provider_sessions BEGIN
INSERT INTO provider_attachment_order(session_id,chat_id,ordinal) SELECT NEW.id,NEW.chat_id,COALESCE(MAX(ordinal),0)+1 FROM provider_attachment_order WHERE chat_id=NEW.chat_id;
END;
CREATE TABLE IF NOT EXISTS recycle_pins(chat_id TEXT NOT NULL REFERENCES chat_recycle(chat_id),workspace_id TEXT NOT NULL,position INTEGER NOT NULL CHECK(position>=0),value BLOB NOT NULL CHECK(length(value)<=8192),PRIMARY KEY(chat_id,workspace_id,position));
CREATE TABLE IF NOT EXISTS recycle_native_results(chat_id TEXT NOT NULL REFERENCES chat_recycle(chat_id),session_id TEXT NOT NULL REFERENCES provider_sessions(id),value BLOB NOT NULL CHECK(length(value)<=8192),PRIMARY KEY(chat_id,session_id));
`

// RecycleChat exposes retained display metadata only under the bin token.
// It does not make the hidden chat available to runtime or history APIs.
func (s *Store) RecycleChat(ctx context.Context, id, token string) (Chat, error) {
	if err := checkRecycleToken(ctx, s.db, id, token, ""); err != nil {
		return Chat{}, err
	}
	var chat Chat
	var updated int64
	err := s.db.QueryRowContext(ctx, `SELECT c.id,c.workspace,c.title,c.active_session,c.generation,c.updated_at,c.head,COALESCE(p.provider,''),COALESCE(p.model,''),EXISTS(SELECT 1 FROM imported_unavailable_history u WHERE u.chat_id=c.id) FROM chats c LEFT JOIN provider_sessions p ON p.id=c.active_session AND p.chat_id=c.id WHERE c.id=? AND c.visible=0 AND c.deleting=0`, id).Scan(&chat.ID, &chat.Workspace, &chat.Title, &chat.ActiveSessionID, &chat.Generation, &updated, &chat.Head, &chat.Provider, &chat.Model, &chat.HistoryUnavailable)
	chat.UpdatedAt = formatChatActivity(updated)
	return chat, err
}

// CleanupAttachments inventories active copies without native discovery.
func (s *Store) CleanupAttachments(ctx context.Context, id, afterSession string, limit int) ([]RecycleAttachment, error) {
	if err := chatAvailable(ctx, s.db, id); err != nil {
		return nil, err
	}
	return s.cleanupAttachments(ctx, id, afterSession, limit)
}

func checkRecycleToken(ctx context.Context, q chatQueryer, id, token, phase string) error {
	entry, err := recycleEntry(ctx, q, id)
	if err != nil {
		return err
	}
	if token == "" || entry.Token != token || phase != "" && entry.Phase != phase {
		return ErrRecycleChanged
	}
	return nil
}

type RecyclePin struct {
	WorkspaceID string          `json:"workspaceId"`
	Position    int             `json:"position"`
	Value       json.RawMessage `json:"value"`
}

// SaveRecyclePin retains one selected chat pin, never a workspace/settings blob.
func (s *Store) SaveRecyclePin(ctx context.Context, id, token string, pin RecyclePin) error {
	var identity struct{ Kind, Session string }
	if pin.WorkspaceID == "" || !small(pin.WorkspaceID) || pin.Position < 0 || len(pin.Value) > MetadataBytes || json.Unmarshal(pin.Value, &identity) != nil || identity.Kind != "chat" || identity.Session != id {
		return ErrInvalid
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = checkRecycleToken(ctx, tx, id, token, "retaining"); err != nil {
		return err
	}
	entry, err := recycleEntry(ctx, tx, id)
	if err != nil {
		return err
	}
	if entry.PinsSaved {
		return ErrRecycleChanged
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO recycle_pins(chat_id,workspace_id,position,value) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", id, pin.WorkspaceID, pin.Position, []byte(pin.Value)); err != nil {
		return err
	}
	var saved []byte
	if err = tx.QueryRowContext(ctx, "SELECT value FROM recycle_pins WHERE chat_id=? AND workspace_id=? AND position=?", id, pin.WorkspaceID, pin.Position).Scan(&saved); err != nil {
		return err
	}
	if !bytes.Equal(saved, pin.Value) {
		return ErrRecycleChanged
	}
	return tx.Commit()
}

func (s *Store) RecyclePins(ctx context.Context, id, token, afterWorkspace string, afterPosition, limit int) ([]RecyclePin, error) {
	if !small(afterWorkspace) || afterPosition < -1 || limit < 1 || limit > 32 {
		return nil, ErrInvalid
	}
	if err := checkRecycleToken(ctx, s.db, id, token, ""); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT workspace_id,position,value FROM recycle_pins WHERE chat_id=? AND (workspace_id,position)>(?,?) ORDER BY workspace_id,position LIMIT ?", id, afterWorkspace, afterPosition, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecyclePin{}
	for rows.Next() {
		var pin RecyclePin
		if err = rows.Scan(&pin.WorkspaceID, &pin.Position, &pin.Value); err != nil {
			return nil, err
		}
		out = append(out, pin)
	}
	return out, rows.Err()
}

// ClearRestoredPinsBatch runs only after the host restored settings and pins.
func (s *Store) ClearRestoredPinsBatch(ctx context.Context, id, token string) (int64, error) {
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err = checkRecycleToken(ctx, tx, id, token, "restored_cleanup"); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM recycle_pins WHERE (chat_id,workspace_id,position) IN (SELECT chat_id,workspace_id,position FROM recycle_pins WHERE chat_id=? ORDER BY workspace_id,position LIMIT 32)", id)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

type RecycleNativeResult struct {
	Deletion    string `json:"deletion"`
	CopyRemains bool   `json:"copyRemains"`
	Reason      string `json:"reason"`
}

type RecycleAttachment struct {
	SessionID    string               `json:"sessionId"`
	Provider     string               `json:"provider"`
	NativeID     string               `json:"nativeId"`
	Order        int64                `json:"order,string"`
	OrderKnown   bool                 `json:"orderKnown"`
	NativeResult *RecycleNativeResult `json:"nativeResult,omitempty"`
}

// RecycleAttachments includes every recorded provider copy without discovery.
// Pages use the stable session key, independently of native creation chronology.
// The host uses OrderKnown/Order when arranging documented deletion attempts.
func (s *Store) RecycleAttachments(ctx context.Context, id, token, afterSession string, limit int) ([]RecycleAttachment, error) {
	if err := checkRecycleToken(ctx, s.db, id, token, ""); err != nil {
		return nil, err
	}
	return s.cleanupAttachments(ctx, id, afterSession, limit)
}

func (s *Store) cleanupAttachments(ctx context.Context, id, afterSession string, limit int) ([]RecycleAttachment, error) {
	if !small(afterSession) || limit < 1 || limit > 32 {
		return nil, ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.id,p.provider,p.native_id,COALESCE(o.ordinal,0),r.value
FROM provider_sessions p LEFT JOIN provider_attachment_order o ON o.session_id=p.id
LEFT JOIN recycle_native_results r ON r.chat_id=p.chat_id AND r.session_id=p.id
WHERE p.chat_id=? AND p.id>?
ORDER BY p.id LIMIT ?`, id, afterSession, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecycleAttachment{}
	for rows.Next() {
		var item RecycleAttachment
		var value []byte
		if err = rows.Scan(&item.SessionID, &item.Provider, &item.NativeID, &item.Order, &value); err != nil {
			return nil, err
		}
		item.OrderKnown = item.Order > 0
		if value != nil {
			item.NativeResult = &RecycleNativeResult{}
			if err = json.Unmarshal(value, item.NativeResult); err != nil {
				return nil, err
			}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// RecordRecycleNativeResult persists a host-observed outcome for an owned copy.
// It never calls the provider or accepts identities outside this stable chat.
func (s *Store) RecordRecycleNativeResult(ctx context.Context, id, token, session string, result RecycleNativeResult) error {
	if result.Deletion != "supported" && result.Deletion != "unsupported" && result.Deletion != "unknown" || !small(result.Reason) || result.Deletion != "supported" && !result.CopyRemains {
		return ErrInvalid
	}
	value, err := json.Marshal(result)
	if err != nil || len(value) > MetadataBytes {
		return ErrInvalid
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = checkRecycleToken(ctx, tx, id, token, "finalizing"); err != nil {
		return err
	}
	var owned bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM provider_sessions WHERE chat_id=? AND id=?)", id, session).Scan(&owned); err != nil {
		return err
	}
	if !owned {
		return ErrInvalid
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO recycle_native_results(chat_id,session_id,value) VALUES(?,?,?) ON CONFLICT DO NOTHING", id, session, value); err != nil {
		return err
	}
	var saved []byte
	if err = tx.QueryRowContext(ctx, "SELECT value FROM recycle_native_results WHERE chat_id=? AND session_id=?", id, session).Scan(&saved); err != nil {
		return err
	}
	if !bytes.Equal(saved, value) {
		return ErrRecycleChanged
	}
	return tx.Commit()
}
