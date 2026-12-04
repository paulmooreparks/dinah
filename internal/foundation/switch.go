package foundation

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"studio/internal/keylock"
)

var switchLocks keylock.Set
var ErrSwitchChanged = errors.New("the chat changed while switching provider")
var ErrSwitchActivationUnknown = errors.New("the target activation outcome is unknown; reopen the chat before retrying")

func (s *Store) switchFence(ctx context.Context, chat string) (int64, error) {
	var through int64
	err := s.db.QueryRowContext(ctx, "SELECT next_seq-1 FROM chats WHERE id=?", chat).Scan(&through)
	return through, err
}

// Switch performs only the approved four steps. A failed first submission keeps
// the new active identity and an explicit outcome, without retrying anything.
func (s *Store) Switch(ctx context.Context, request SwitchRequest, host SwitchHost) (result SwitchResult, err error) {
	if request.ChatID == "" || request.Provider == "" || !small(request.ChatID) || !small(request.Provider) || !small(request.Model) || len(request.Options) > MetadataBytes || len(request.Options) > 0 && !json.Valid(request.Options) || host.EndTurn == nil || host.WriteExport == nil || host.Allocate == nil || host.Activated == nil || host.Send == nil {
		return result, ErrInvalid
	}
	unlock := switchLocks.Lock(s.root + "\x00" + request.ChatID)
	defer unlock()
	if err = ctx.Err(); err != nil {
		return result, err
	}
	source, err := s.Chat(ctx, request.ChatID)
	if err != nil {
		return result, err
	}
	if err = chatWritable(ctx, s.db, source.ID); err != nil {
		return result, err
	}
	if source.Generation == 1<<63-1 || request.ExpectedGeneration != 0 && request.ExpectedGeneration != source.Generation {
		return result, ErrSwitchChanged
	}
	phase := func(p SwitchPhase) {
		result.Phase = p
		if host.Phase != nil {
			host.Phase(p)
		}
	}
	phase(SwitchEndTurn)
	release, endErr := host.EndTurn(ctx, source, request.Cancel)
	if release != nil {
		defer release()
	}
	if endErr != nil {
		return result, endErr
	}
	current, err := s.Chat(ctx, source.ID)
	if err != nil {
		return result, err
	}
	if current.Generation != source.Generation || current.ActiveSessionID != source.ActiveSessionID {
		return result, ErrSwitchChanged
	}
	through, err := s.switchFence(ctx, source.ID)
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
			if e := os.Remove(file.path); e != nil && !errors.Is(e, os.ErrNotExist) {
				err = errors.Join(err, e)
			}
		}
	}()
	phase(SwitchAllocateTarget)
	target, err := host.Allocate(ctx, SwitchTarget{Chat: source, Provider: request.Provider, Model: request.Model, Options: append(json.RawMessage(nil), request.Options...)})
	activated := false
	defer func() {
		if !activated && host.Discard != nil && target.ID != "" {
			host.Discard(target)
		}
	}()
	if err != nil {
		return result, err
	}
	if target.ID == "" || target.ChatID != source.ID || target.Provider != request.Provider || target.NativeID == "" || !small(target.ID) || !small(target.NativeID) || !small(target.Model) || len(target.Options) > MetadataBytes || len(target.Options) > 0 && !json.Valid(target.Options) {
		return result, ErrInvalid
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	file, err = s.publishSwitchExport(file, source.ID, target.ID, through)
	if err != nil {
		return result, err
	}
	brief, err := s.serializedHandoffBrief(ctx, source.ID, through, file.path)
	if err != nil {
		return result, err
	}
	phase(SwitchActivateAndSend)
	result.Status = SwitchSendUnknown
	result.ExportPath, result.ExportBytes, result.ExportSHA256 = file.path, file.bytes, file.digest
	attachment, err := s.activateSwitch(ctx, source, target, through, file)
	if err != nil {
		if errors.Is(err, ErrSwitchActivationUnknown) {
			// A failed commit call cannot prove rollback. Keep the artifact and
			// prepared native session, and never send under an uncertain binding.
			keep, activated = true, true
		}
		return result, err
	}
	activated, keep = true, true
	result.Attachment = attachment
	result.Status = SwitchSendUnknown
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
	// A cancelled context cannot authorize a durable success transition. The
	// initial unknown state remains safe if the caller is already gone.
	stateErr := s.RecordSwitchOutcome(ctx, attachment, status)
	if sendErr == nil && status != SwitchSendAccepted {
		sendErr = errors.New("the first handoff submission did not report acceptance")
	}
	return result, errors.Join(sendErr, stateErr)
}

func (s *Store) activateSwitch(ctx context.Context, source Chat, target ProviderSession, through int64, file switchExport) (SwitchAttachment, error) {
	var out SwitchAttachment
	if len(target.Options) == 0 {
		target.Options = json.RawMessage(`{}`)
	} else {
		target.Options = append(json.RawMessage(nil), target.Options...)
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "UPDATE chats SET active_session=?,generation=generation+1 WHERE id=? AND active_session=? AND generation=? AND next_seq-1=? AND workspace=? AND deleting=0", target.ID, source.ID, source.ActiveSessionID, source.Generation, through, source.Workspace)
	if err != nil {
		return out, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return out, err
	}
	if n != 1 {
		return out, ErrSwitchChanged
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO provider_sessions(id,chat_id,provider,native_id,model,options,state,export_name,export_through,export_bytes,export_sha256) VALUES(?,?,?,?,?,?,?,?,?,?,?)", target.ID, source.ID, target.Provider, target.NativeID, target.Model, []byte(target.Options), "handoff-unknown", filepath.Base(file.path), through, file.bytes, file.digest); err != nil {
		return out, err
	}
	if source.ActiveSessionID != "" {
		if _, err = tx.ExecContext(ctx, "UPDATE provider_sessions SET state='inactive' WHERE id=? AND chat_id=?", source.ActiveSessionID, source.ID); err != nil {
			return out, err
		}
	}
	var activity int64
	if err = tx.QueryRowContext(ctx, "SELECT title,updated_at FROM chats WHERE id=?", source.ID).Scan(&source.Title, &activity); err != nil {
		return out, err
	}
	source.UpdatedAt = time.UnixMicro(activity).UTC().Format(time.RFC3339Nano)
	if err = tx.Commit(); err != nil {
		return out, errors.Join(ErrSwitchActivationUnknown, err)
	}
	source.ActiveSessionID = target.ID
	source.Generation++
	source.Provider, target.ChatID = target.Provider, source.ID
	source.Model = target.Model
	return SwitchAttachment{Chat: source, Session: target, Through: through}, nil
}

// RecordSwitchOutcome is generation-fenced, so an older response cannot alter
// the status of a later active attachment. It performs no provider work.
func (s *Store) RecordSwitchOutcome(ctx context.Context, a SwitchAttachment, status SwitchSendStatus) error {
	if err := chatAvailable(ctx, s.db, a.Chat.ID); err != nil {
		return err
	}
	state := "handoff-unknown"
	switch status {
	case SwitchSendAccepted:
		state = "active"
	case SwitchSendRejected:
		state = "handoff-failed"
	case SwitchSendUnknown:
	default:
		return ErrInvalid
	}
	result, err := s.db.ExecContext(ctx, "UPDATE provider_sessions SET state=? WHERE id=? AND chat_id=? AND EXISTS(SELECT 1 FROM chats WHERE id=? AND active_session=? AND generation=? AND deleting=0)", state, a.Session.ID, a.Chat.ID, a.Chat.ID, a.Session.ID, a.Chat.Generation)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrSwitchChanged
	}
	return nil
}

func (s *Store) SwitchOutcome(ctx context.Context, chat string) (SwitchSendStatus, error) {
	if err := chatAvailable(ctx, s.db, chat); err != nil {
		return "", err
	}
	var state string
	err := s.db.QueryRowContext(ctx, "SELECT p.state FROM chats c JOIN provider_sessions p ON p.id=c.active_session WHERE c.id=?", chat).Scan(&state)
	if err != nil {
		return "", err
	}
	switch state {
	case "active":
		return SwitchSendAccepted, nil
	case "handoff-failed":
		return SwitchSendRejected, nil
	default:
		return SwitchSendUnknown, nil
	}
}
