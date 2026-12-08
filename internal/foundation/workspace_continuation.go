package foundation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"studio/internal/layout"
)

type WorkspaceContinuationRequest struct {
	ChatID, Workspace                   string
	ExpectedGeneration, ExpectedThrough int64
	Options                             json.RawMessage
}

type WorkspaceContinuationLink struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Through     int64  `json:"through,string"`
}

var ErrContinuedChat = errors.New("this chat continues in another workspace; open its continuation")

// physicalDeletionAllowed protects a non-shared deletion if continuation
// ownership changed after entry-point selection. The caller must retry against
// the current metadata rather than erase a newly shared segment.
func physicalDeletionAllowed(ctx context.Context, q chatQueryer, id string) error {
	if err := chatNotRecycled(ctx, q, id); err != nil {
		return err
	}
	var shared bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM chat_history_owners WHERE owner_chat=? OR segment_chat=?) OR EXISTS(SELECT 1 FROM workspace_continuations WHERE source=?)`, id, id, id).Scan(&shared)
	if err != nil {
		return err
	}
	if shared {
		return ErrSwitchChanged
	}
	return nil
}

func chatWritable(ctx context.Context, q chatQueryer, id string) error {
	if err := chatAvailable(ctx, q, id); err != nil {
		return err
	}
	var head bool
	if err := q.QueryRowContext(ctx, "SELECT head FROM chats WHERE id=?", id).Scan(&head); err != nil {
		return err
	}
	if !head {
		return ErrContinuedChat
	}
	return nil
}

type HistorySegment struct {
	ChatID  string `json:"chatId"`
	Through int64  `json:"through,string"`
}

// AuthorizeHistoryMessage grants no access to descendants, siblings or rows past
// a committed ancestor fence. Callers must still authorize the destination chat.
func (s *Store) AuthorizeHistoryMessage(ctx context.Context, destination string, key MessageKey) error {
	if key.Seq < 1 || key.ChatID == "" {
		return ErrInvalid
	}
	segments, err := s.HistorySegments(ctx, destination, 0)
	if err != nil {
		return err
	}
	for _, segment := range segments {
		if segment.ChatID == key.ChatID && key.Seq <= segment.Through {
			return nil
		}
	}
	return ErrHandoffDenied
}

// AuthorizeHistoryMessageAtFence preserves an older cursor's ceiling. Ancestor
// fences must match exactly; a live destination snapshot may precede its end.
func (s *Store) AuthorizeHistoryMessageAtFence(ctx context.Context, destination string, key MessageKey, expectedFence int64) error {
	if expectedFence < 0 || key.Seq < 1 || key.Seq > expectedFence {
		return ErrHandoffDenied
	}
	return s.AuthorizeHistorySegmentAtFence(ctx, destination, key.ChatID, expectedFence)
}

func (s *Store) AuthorizeHistorySegmentAtFence(ctx context.Context, destination, source string, expectedFence int64) error {
	if source == "" || expectedFence < 0 {
		return ErrHandoffDenied
	}
	if scope, ok := ctx.Value(historyScopeKey{}).(*historyScope); ok {
		if !scope.active.Load() || scope.store != s || scope.chat != destination {
			return ErrInvalid
		}
		if scope.bounded && (scope.segment != source || scope.fence != expectedFence) {
			return ErrHandoffDenied
		}
	}
	segments, err := s.HistorySegments(ctx, destination, 0)
	if err != nil {
		return err
	}
	for _, segment := range segments {
		if segment.ChatID != source {
			continue
		}
		if source == destination && expectedFence <= segment.Through || source != destination && expectedFence == segment.Through {
			return nil
		}
		return ErrHandoffDenied
	}
	return ErrHandoffDenied
}

// HistorySegments returns oldest first, with original keys and immutable fences.
// Zero is an empty ancestor fence, rather than the unfenced WalkMessages sentinel.
func (s *Store) HistorySegments(ctx context.Context, id string, through int64) ([]HistorySegment, error) {
	if through < 0 {
		return nil, ErrInvalid
	}
	if err := chatAvailable(ctx, s.db, id); err != nil {
		return nil, err
	}
	return historySegments(ctx, s.db, id, through)
}

type historySegmentQueryer interface {
	chatQueryer
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Internal metadata resolution also serves finalization under its bin token.
// Public history access always retains the visible-destination check above.
func historySegments(ctx context.Context, q historySegmentQueryer, id string, through int64) ([]HistorySegment, error) {
	if through == 0 {
		if err := q.QueryRowContext(ctx, "SELECT next_seq-1 FROM chats WHERE id=? AND deleting=0", id).Scan(&through); err != nil {
			return nil, err
		}
	}
	rows, err := q.QueryContext(ctx, "SELECT o.segment_chat,o.ordinal,o.through_seq,c.deleting FROM chat_history_owners o JOIN chats c ON c.id=o.segment_chat WHERE o.owner_chat=? ORDER BY o.ordinal LIMIT 100", id)
	if err != nil {
		return nil, err
	}
	segments := []HistorySegment{}
	seen := map[string]bool{id: true}
	for rows.Next() {
		var segment HistorySegment
		var ordinal int
		var deleting bool
		if err = rows.Scan(&segment.ChatID, &ordinal, &segment.Through, &deleting); err != nil {
			break
		}
		if len(segments) >= 99 || ordinal != len(segments) || segment.Through < 0 || seen[segment.ChatID] || deleting {
			err = ErrInvalid
			break
		}
		seen[segment.ChatID] = true
		segments = append(segments, segment)
	}
	err = errors.Join(err, rows.Err(), rows.Close())
	if err != nil {
		return nil, err
	}
	segments = append(segments, HistorySegment{ChatID: id, Through: through})
	for i, segment := range segments {
		var parent string
		var fence int64
		e := q.QueryRowContext(ctx, "SELECT source,through_seq FROM workspace_continuations WHERE destination=?", segment.ChatID).Scan(&parent, &fence)
		if i == 0 {
			if !errors.Is(e, sql.ErrNoRows) {
				if e != nil {
					return nil, e
				}
				return nil, ErrInvalid
			}
			continue
		}
		if e != nil {
			return nil, e
		}
		if parent != segments[i-1].ChatID || fence != segments[i-1].Through {
			return nil, ErrInvalid
		}
	}
	return segments, nil
}

// ContinuationLinks reads the immutable parent and the adjacent current route.
// A historical branch outside the current head's ancestry has no current child.
func (s *Store) ContinuationLinks(ctx context.Context, id string) (parent, child WorkspaceContinuationLink, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	if err = chatAvailable(ctx, tx, id); err != nil {
		return
	}
	err = tx.QueryRowContext(ctx, "SELECT source,destination,through_seq FROM workspace_continuations WHERE destination=?", id).Scan(&parent.Source, &parent.Destination, &parent.Through)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err != nil {
		return
	}
	var current string
	err = tx.QueryRowContext(ctx, `SELECT h.id FROM chats source JOIN chats h ON COALESCE(NULLIF(h.recipient,''),h.id)=COALESCE(NULLIF(source.recipient,''),source.id) WHERE source.id=? AND h.visible=1 AND h.head=1 AND h.deleting=0`, id).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
		return
	}
	if err != nil || current == id {
		return
	}
	segments, err := historySegments(ctx, tx, current, 0)
	if err != nil {
		return
	}
	for i, segment := range segments {
		if segment.ChatID == id && i+1 < len(segments) {
			err = tx.QueryRowContext(ctx, "SELECT source,destination,through_seq FROM workspace_continuations WHERE source=? AND destination=?", id, segments[i+1].ChatID).Scan(&child.Source, &child.Destination, &child.Through)
			return
		}
	}
	return
}

// ContinuationIdentity resolves a stable recipient and its current chat using
// bounded metadata reads. Missing/deleting segments fail instead of shortening history.
func (s *Store) ContinuationIdentity(ctx context.Context, id string) (recipient, current string, err error) {
	if err = chatAvailable(ctx, s.db, id); err != nil {
		return
	}
	err = s.db.QueryRowContext(ctx, "SELECT COALESCE(NULLIF(recipient,''),id) FROM chats WHERE id=?", id).Scan(&recipient)
	if err != nil {
		return
	}
	current, err = s.RecipientHead(ctx, recipient)
	return
}

// RecipientHead resolves bus identity separately from visible chat lookup.
func (s *Store) RecipientHead(ctx context.Context, recipient string) (string, error) {
	var current string
	err := s.db.QueryRowContext(ctx, "SELECT id FROM chats WHERE COALESCE(NULLIF(recipient,''),id)=? AND visible=1 AND head=1 AND deleting=0", recipient).Scan(&current)
	if err == nil {
		_, err = s.HistorySegments(ctx, current, 0)
	}
	return current, err
}

func (s *Store) RecipientWorkspace(ctx context.Context, recipient string) (string, error) {
	current, err := s.RecipientHead(ctx, recipient)
	if err != nil {
		return "", err
	}
	var workspace string
	err = s.db.QueryRowContext(ctx, "SELECT workspace FROM imported_recipient_homes WHERE recipient=?", recipient).Scan(&workspace)
	if !errors.Is(err, sql.ErrNoRows) {
		return workspace, err
	}
	segments, err := s.HistorySegments(ctx, current, 0)
	if err != nil {
		return "", err
	}
	err = s.db.QueryRowContext(ctx, "SELECT workspace FROM chats WHERE id=? AND deleting=0", segments[0].ChatID).Scan(&workspace)
	return workspace, err
}

// ContinueWorkspace publishes a new logical chat and historical link together.
// The source attachment remains intact. Native callbacks never run in a transaction.
func (s *Store) ContinueWorkspace(ctx context.Context, r WorkspaceContinuationRequest, host SwitchHost) (result SwitchResult, err error) {
	if r.ChatID == "" || !small(r.ChatID) || !filepath.IsAbs(r.Workspace) || !small(r.Workspace) || r.ExpectedGeneration < 1 || r.ExpectedThrough < 0 || len(r.Options) > MetadataBytes || len(r.Options) > 0 && !json.Valid(r.Options) || host.EndTurn == nil || host.WriteExport == nil || host.Allocate == nil || host.Activated == nil || host.Send == nil {
		return result, ErrInvalid
	}
	unlock := switchLocks.Lock(s.root + "\x00" + r.ChatID)
	defer unlock()
	source, err := s.Chat(ctx, r.ChatID)
	if err != nil {
		return result, err
	}
	if layout.SamePath(source.Workspace, r.Workspace) {
		return result, ErrInvalid
	}
	if source.Generation != r.ExpectedGeneration {
		return result, ErrSwitchChanged
	}
	if !source.Head {
		return result, ErrSwitchChanged
	}
	segments, err := s.HistorySegments(ctx, source.ID, r.ExpectedThrough)
	if err != nil {
		return result, err
	}
	if len(segments) >= 100 {
		return result, ErrInvalid
	}
	phase := func(p SwitchPhase) {
		result.Phase = p
		if host.Phase != nil {
			host.Phase(p)
		}
	}
	phase(SwitchEndTurn)
	release, err := host.EndTurn(ctx, source, false)
	if release != nil {
		defer release()
	}
	if err != nil {
		return result, err
	}
	through, err := s.switchFence(ctx, source.ID)
	if err != nil {
		return result, err
	}
	if through != r.ExpectedThrough {
		return result, ErrSwitchChanged
	}
	session, err := s.Session(ctx, source.ActiveSessionID)
	if err != nil {
		return result, err
	}
	phase(SwitchExportHistory)
	file, err := s.createSerializedSwitchExport(ctx, source, through, host.WriteExport)
	if err != nil {
		return result, err
	}
	keep := false
	defer func() {
		if !keep {
			err = errors.Join(err, os.Remove(file.path))
		}
	}()
	destination := Chat{ID: NewID(), Workspace: r.Workspace, Title: source.Title, Generation: 1, Provider: session.Provider, Head: true}
	phase(SwitchAllocateTarget)
	target, err := host.Allocate(ctx, SwitchTarget{Chat: destination, Provider: session.Provider, Options: append(json.RawMessage(nil), r.Options...)})
	activated := false
	defer func() {
		if !activated && target.ID != "" && host.Discard != nil {
			host.Discard(target)
		}
	}()
	if err != nil {
		return result, err
	}
	if target.ID == "" || !small(target.ID) || target.ChatID != destination.ID || target.Provider != session.Provider || target.NativeID == "" || !small(target.NativeID) || !small(target.Model) || len(target.Options) > MetadataBytes || len(target.Options) > 0 && !json.Valid(target.Options) {
		return result, ErrInvalid
	}
	file, err = s.publishSwitchExport(file, destination.ID, target.ID, through)
	if err != nil {
		return result, err
	}
	brief, err := s.serializedHandoffBrief(ctx, source.ID, through, file.path)
	if err != nil {
		return result, err
	}
	phase(SwitchActivateAndSend)
	result.ExportPath, result.ExportBytes, result.ExportSHA256 = file.path, file.bytes, file.digest
	attachment, err := s.activateWorkspaceContinuation(ctx, source, destination, target, through, file)
	if err != nil {
		if errors.Is(err, ErrSwitchActivationUnknown) {
			keep, activated = true, true
		}
		return result, err
	}
	keep, activated = true, true
	result.Attachment, result.Status = attachment, SwitchSendUnknown
	host.Activated(attachment)
	resource, err := handoffResource(file.path)
	if err != nil {
		return result, err
	}
	status, sendErr := host.Send(ctx, SwitchDelivery{Attachment: attachment, Brief: brief, Resource: resource})
	if status != SwitchSendAccepted && status != SwitchSendRejected && status != SwitchSendUnknown || status == SwitchSendAccepted && sendErr != nil {
		status = SwitchSendUnknown
	}
	result.Status = status
	if sendErr == nil && status != SwitchSendAccepted {
		sendErr = errors.New("the first handoff submission did not report acceptance")
	}
	return result, errors.Join(sendErr, s.RecordSwitchOutcome(ctx, attachment, status))
}

func (s *Store) activateWorkspaceContinuation(ctx context.Context, source, destination Chat, target ProviderSession, through int64, file switchExport) (SwitchAttachment, error) {
	segments, err := s.HistorySegments(ctx, source.ID, through)
	if err != nil {
		return SwitchAttachment{}, err
	}
	root, _, err := s.ContinuationIdentity(ctx, source.ID)
	if err != nil {
		return SwitchAttachment{}, err
	}
	if len(target.Options) == 0 {
		target.Options = json.RawMessage(`{}`)
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SwitchAttachment{}, err
	}
	defer tx.Rollback()
	var matches int
	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM chats WHERE id=? AND active_session=? AND generation=? AND next_seq-1=? AND workspace=? AND deleting=0 AND visible=1 AND head=1`, source.ID, source.ActiveSessionID, source.Generation, through, source.Workspace).Scan(&matches)
	if err != nil {
		return SwitchAttachment{}, err
	}
	if matches != 1 {
		return SwitchAttachment{}, ErrSwitchChanged
	}
	changed, err := tx.ExecContext(ctx, "UPDATE chats SET head=0 WHERE id=? AND visible=1 AND head=1", source.ID)
	if err != nil {
		return SwitchAttachment{}, err
	}
	if n, e := changed.RowsAffected(); e != nil || n != 1 {
		return SwitchAttachment{}, errors.Join(ErrSwitchChanged, e)
	}
	at := time.Now().UTC()
	destination.UpdatedAt = at.Format(time.RFC3339Nano)
	destination.ActiveSessionID = target.ID
	destination.Model = target.Model
	_, err = tx.ExecContext(ctx, "INSERT INTO chats(id,workspace,title,active_session,workspace_key,search_title,updated_at,recipient) VALUES(?,?,?,?,?,?,?,?)", destination.ID, destination.Workspace, destination.Title, target.ID, workspaceKey(destination.Workspace), foldCatalog(destination.Title), at.UnixMicro(), root)
	if err != nil {
		return SwitchAttachment{}, err
	}
	for ordinal, segment := range segments {
		if _, err = tx.ExecContext(ctx, "INSERT INTO chat_history_owners(owner_chat,segment_chat,ordinal,through_seq) VALUES(?,?,?,?)", destination.ID, segment.ChatID, ordinal, segment.Through); err != nil {
			return SwitchAttachment{}, err
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO provider_sessions(id,chat_id,provider,native_id,model,options,state,export_name,export_through,export_bytes,export_sha256) VALUES(?,?,?,?,?,?,?,?,?,?,?)", target.ID, destination.ID, target.Provider, target.NativeID, target.Model, []byte(target.Options), "handoff-unknown", filepath.Base(file.path), through, file.bytes, file.digest)
	if err != nil {
		return SwitchAttachment{}, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO workspace_continuations(source,destination,through_seq) VALUES(?,?,?)", source.ID, destination.ID, through)
	if err != nil {
		return SwitchAttachment{}, err
	}
	if err = tx.Commit(); err != nil {
		return SwitchAttachment{}, errors.Join(ErrSwitchActivationUnknown, err)
	}
	return SwitchAttachment{Chat: destination, Session: target, Through: through}, nil
}
