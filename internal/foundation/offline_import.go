package foundation

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
	"unicode/utf8"

	"studio/internal/statefile"
)

// ImportOffline publishes a complete graph in one database transaction. The
// exclusion must cover every opener of this target until release. The source
// readers must be repeatable and read-only; an exact retry verifies their bytes.
func (s *Store) ImportOffline(ctx context.Context, plan OfflineImportPlan, exclude func(context.Context) (func(), error)) (result OfflineImportResult, err error) {
	if exclude == nil {
		return result, ErrInvalid
	}
	release, err := exclude(ctx)
	if err != nil {
		return result, err
	}
	if release == nil {
		return result, ErrInvalid
	}
	defer release()
	if s.display.enabled.Load() {
		return result, ErrInvalid
	}
	validated, err := validateOfflineImport(&plan)
	if err != nil {
		return result, err
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	created := []string{}
	committing := false
	defer func() {
		_ = tx.Rollback()
		if err != nil && !committing {
			for _, path := range created {
				err = errors.Join(err, os.Remove(path))
			}
		}
	}()
	var prior string
	err = tx.QueryRowContext(ctx, `SELECT digest FROM offline_import_receipts WHERE id=?`, plan.ID).Scan(&prior)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	retry := err == nil
	digest := sha256.New()
	encoder := json.NewEncoder(digest)
	// Hash the manifest in pieces. No whole-profile serialization is needed.
	// The raw JSON fields are also encoded as bytes below, so a whitespace-only
	// change cannot masquerade as an exact retry.
	if err = encoder.Encode([]any{"foundation-offline-import-v1", plan.ID, plan.CapturedAt, len(plan.Recipients), len(plan.Chats), len(plan.Tombstones)}); err != nil {
		return result, err
	}
	if err = encoder.Encode(plan.Recipients); err != nil {
		return result, err
	}
	if err = encoder.Encode(plan.Tombstones); err != nil {
		return result, err
	}
	if !retry {
		if err = checkImportCollisions(ctx, tx, plan); err != nil {
			return result, err
		}
		if err = insertImportGraph(ctx, tx, plan, validated); err != nil {
			return result, err
		}
	}
	for _, c := range plan.Chats {
		if err = encoder.Encode(c); err != nil {
			return result, err
		}
		if err = consumeImportMetadata(ctx, tx, encoder, c.Chat.ID, "chat", c.LegacyMetadataReader, retry); err != nil {
			return result, err
		}
		for _, attachment := range c.Attachments {
			if err = encoder.Encode([]byte(attachment.Session.Options)); err != nil {
				return result, err
			}
		}
		if c.Recycle != nil {
			if err = consumeImportMetadata(ctx, tx, encoder, c.Chat.ID, "recycle", c.Recycle.SourceMetadataReader, retry); err != nil {
				return result, err
			}
			for _, pin := range c.Recycle.Pins {
				if err = encoder.Encode([]byte(pin.Value)); err != nil {
					return result, err
				}
			}
		}
		count := int64(0)
		var yieldErr error
		if c.ReadMessages != nil {
			err = c.ReadMessages(ctx, func(m OfflineMessage) error {
				if yieldErr != nil {
					return yieldErr
				}
				count++
				if count > c.MessageCount || m.Seq != count {
					yieldErr = ErrInvalid
					return yieldErr
				}
				yieldErr = s.consumeImportMessage(ctx, tx, encoder, c, m, retry, &created)
				return yieldErr
			})
			if err != nil {
				return result, err
			}
			if yieldErr != nil {
				return result, yieldErr
			}
		}
		if count != c.MessageCount {
			return result, ErrInvalid
		}
	}
	sum := hex.EncodeToString(digest.Sum(nil))
	result = validated.result
	if retry {
		if prior != sum {
			return OfflineImportResult{}, ErrImportConflict
		}
		result.Repeated = true
		return result, nil
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO offline_import_receipts(id,digest) VALUES(?,?)`, plan.ID, sum); err != nil {
		return OfflineImportResult{}, err
	}
	// Do not remove files on an ambiguous commit error: a committed row may
	// already reference them. A retry verifies the stored receipt and content.
	committing = true
	if err = tx.Commit(); err != nil {
		return OfflineImportResult{}, err
	}
	return result, nil
}

func checkImportCollisions(ctx context.Context, tx *sql.Tx, plan OfflineImportPlan) error {
	for _, id := range plan.Tombstones {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM chats WHERE id=? OR COALESCE(NULLIF(recipient,''),id)=?) OR EXISTS(SELECT 1 FROM chat_tombstones WHERE chat_id=?) OR EXISTS(SELECT 1 FROM imported_recipient_homes WHERE recipient=?)`, id, id, id, id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrImportConflict
		}
	}
	seen := map[string]bool{}
	for _, c := range plan.Chats {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM chats WHERE id=? OR COALESCE(NULLIF(recipient,''),id)=?) OR EXISTS(SELECT 1 FROM chat_tombstones WHERE chat_id=?) OR EXISTS(SELECT 1 FROM imported_recipient_homes WHERE recipient=?)`, c.Chat.ID, c.Chat.ID, c.Chat.ID, c.Chat.ID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrImportConflict
		}
		recipient := effectiveImportRecipient(&c)
		if !seen[recipient] {
			seen[recipient] = true
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM chats WHERE id=? OR COALESCE(NULLIF(recipient,''),id)=?) OR EXISTS(SELECT 1 FROM chat_tombstones WHERE chat_id=?) OR EXISTS(SELECT 1 FROM imported_recipient_homes WHERE recipient=?)`, recipient, recipient, recipient, recipient).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return ErrImportConflict
			}
		}
		for _, a := range c.Attachments {
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM provider_sessions WHERE id=?)`, a.Session.ID).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return ErrImportConflict
			}
		}
	}
	return nil
}

func insertImportGraph(ctx context.Context, tx *sql.Tx, plan OfflineImportPlan, v validatedImport) error {
	for _, r := range plan.Recipients {
		if _, err := tx.ExecContext(ctx, `INSERT INTO imported_recipient_homes VALUES(?,?)`, r.ID, r.WorkspacePath); err != nil {
			return err
		}
	}
	for _, id := range plan.Tombstones {
		if _, err := tx.ExecContext(ctx, `INSERT INTO chat_tombstones(chat_id) VALUES(?)`, id); err != nil {
			return err
		}
	}
	for _, c := range plan.Chats {
		ch := c.Chat
		at, err := importActivity(ch.UpdatedAt)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO chats(id,workspace,title,active_session,next_seq,generation,updated_at,workspace_key,search_title,visible,head,recipient) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, ch.ID, ch.Workspace, ch.Title, ch.ActiveSessionID, c.MessageCount+1, ch.Generation, at, workspaceKey(ch.Workspace), foldCatalog(ch.Title), !c.Finalized && c.Recycle == nil, ch.Head, c.Recipient); err != nil {
			return err
		}
		legacy, recycle := c.LegacyMetadata, []byte{}
		if legacy == nil {
			legacy = []byte{}
		}
		if c.Recycle != nil && c.Recycle.SourceMetadata != nil {
			recycle = c.Recycle.SourceMetadata
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO imported_chat_evidence VALUES(?,?,?,?,?,?)`, ch.ID, c.TranscriptWorkspace, ch.UpdatedAt, legacy, c.InlineParentCount, recycle); err != nil {
			return err
		}
		if ch.HistoryUnavailable {
			if _, err = tx.ExecContext(ctx, `INSERT INTO imported_unavailable_history(chat_id) VALUES(?)`, ch.ID); err != nil {
				return err
			}
		}
		if c.Finalized {
			if _, err = tx.ExecContext(ctx, `INSERT INTO chat_tombstones(chat_id) VALUES(?)`, ch.ID); err != nil {
				return err
			}
		}
		for _, a := range c.Attachments {
			p := a.Session
			options := []byte(p.Options)
			if len(options) == 0 {
				options = []byte("null")
			}
			state := "inactive"
			if p.ID == ch.ActiveSessionID {
				state = "active"
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO provider_sessions(id,chat_id,provider,native_id,model,options,state) VALUES(?,?,?,?,?,?,?)`, p.ID, p.ChatID, p.Provider, p.NativeID, p.Model, options, state); err != nil {
				return err
			}
			metadata := a.NativeMetadata
			if metadata == nil {
				metadata = []byte{}
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO imported_attachment_metadata VALUES(?,?)`, p.ID, metadata); err != nil {
				return err
			}
		}
		// The ordinary insert trigger records allocation chronology. Imported
		// chronology is source evidence and must replace those provisional rows.
		if _, err = tx.ExecContext(ctx, `DELETE FROM provider_attachment_order WHERE chat_id=?`, ch.ID); err != nil {
			return err
		}
		for _, a := range c.Attachments {
			if a.Order > 0 {
				if _, err = tx.ExecContext(ctx, `INSERT INTO provider_attachment_order VALUES(?,?,?)`, a.Session.ID, ch.ID, a.Order); err != nil {
					return err
				}
			}
		}
		if c.Recycle != nil {
			removed := c.Recycle.RemovedAt
			if _, err = tx.ExecContext(ctx, `INSERT INTO chat_recycle(chat_id,token,generation,removed_at,expires_at,pins_saved,phase) VALUES(?,?,?,?,?,1,'retained')`, ch.ID, NewID(), ch.Generation, removed.UnixNano(), c.Recycle.ExpiresAt.UnixNano()); err != nil {
				return err
			}
			for _, pin := range c.Recycle.Pins {
				if _, err = tx.ExecContext(ctx, `INSERT INTO recycle_pins VALUES(?,?,?,?)`, ch.ID, pin.WorkspaceID, pin.Position, []byte(pin.Value)); err != nil {
					return err
				}
			}
		}
	}
	for _, c := range plan.Chats {
		if c.Parent != nil {
			edge := c.Parent
			if _, err := tx.ExecContext(ctx, `INSERT INTO workspace_continuations(source,destination,through_seq) VALUES(?,?,?)`, edge.Source, edge.Destination, edge.Through); err != nil {
				return err
			}
		}
		if !c.Finalized {
			for i, seg := range v.chains[c.Chat.ID] {
				if _, err := tx.ExecContext(ctx, `INSERT INTO chat_history_owners VALUES(?,?,?,?)`, c.Chat.ID, seg.ChatID, i, seg.Through); err != nil {
					return err
				}
			}
		}
	}
	for _, c := range plan.Chats {
		if !c.Finalized {
			if _, err := historySegments(ctx, tx, c.Chat.ID, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) consumeImportMessage(ctx context.Context, tx *sql.Tx, encoder *json.Encoder, c OfflineChat, m OfflineMessage, retry bool, created *[]string) error {
	in := m.Input
	if in.ChatID != c.Chat.ID || !validImportID(in.SessionID) || !validImportID(in.EventID) || !validImportID(in.Role) || !validImportString(in.Kind) || !validImportString(in.Time) || len(in.Metadata) > MetadataBytes || len(in.Content) > 16 {
		return ErrInvalid
	}
	known := false
	for _, a := range c.Attachments {
		if a.Session.ID == in.SessionID {
			known = true
			break
		}
	}
	if !known {
		return ErrInvalid
	}
	if in.Time != "" {
		if _, err := time.Parse(time.RFC3339Nano, in.Time); err != nil {
			return ErrInvalid
		}
	}
	meta := []byte(in.Metadata)
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	if !json.Valid(meta) {
		return ErrInvalid
	}
	if err := encoder.Encode([]any{m.Seq, in.ChatID, in.SessionID, in.EventID, in.Role, in.Kind, in.Time, []byte(in.Metadata), m.Complete}); err != nil {
		return err
	}
	kinds := []string{}
	if in.Text != nil {
		kinds = append(kinds, "text")
	}
	for kind, reader := range in.Content {
		if kind == "" || kind == "text" || len(kind) > 64 || !validImportID(kind) || reader == nil {
			return ErrInvalid
		}
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	if err := encoder.Encode(kinds); err != nil {
		return err
	}
	if !retry {
		if _, err := tx.ExecContext(ctx, `INSERT INTO messages(chat_id,seq,session_id,event_id,role,kind,time,metadata,complete,text_bytes) VALUES(?,?,?,?,?,?,?,?,?,0)`, in.ChatID, m.Seq, in.SessionID, in.EventID, in.Role, in.Kind, in.Time, meta, m.Complete); err != nil {
			return err
		}
	}
	key := MessageKey{in.ChatID, m.Seq}
	for _, kind := range kinds {
		source := in.Text
		if kind != "text" {
			source = in.Content[kind]
		}
		n, h, err := consumeImportText(ctx, tx, key, kind, source, retry)
		if err != nil {
			return err
		}
		if err = encoder.Encode([]any{kind, n, h}); err != nil {
			return err
		}
		if !retry && kind == "text" {
			if _, err = tx.ExecContext(ctx, `UPDATE messages SET text_bytes=? WHERE chat_id=? AND seq=?`, n, key.ChatID, key.Seq); err != nil {
				return err
			}
		}
	}
	if err := encoder.Encode(len(m.Pictures)); err != nil {
		return err
	}
	for i, picture := range m.Pictures {
		if picture.Reader == nil || picture.MediaType == "" || len(picture.MediaType) > 128 || !validImportID(picture.MediaType) {
			return ErrInvalid
		}
		hash, n, err := s.consumeImportPicture(ctx, picture.Reader, retry, created)
		if err != nil {
			return err
		}
		if err = encoder.Encode([]any{i, picture.MediaType, n, hash}); err != nil {
			return err
		}
		if !retry {
			if _, err = tx.ExecContext(ctx, `INSERT INTO message_pictures VALUES(?,?,?,?,?)`, key.ChatID, key.Seq, hash, picture.MediaType, i); err != nil {
				return err
			}
		}
	}
	return nil
}

// Consume one body in scalar-safe chunks without materializing a transcript.
func consumeImportText(ctx context.Context, tx *sql.Tx, key MessageKey, kind string, input io.Reader, retry bool) (offset int64, digest string, err error) {
	reader := bufio.NewReaderSize(input, ChunkBytes)
	h := sha256.New()
	var ordinal int64
	for {
		if err = ctx.Err(); err != nil {
			return
		}
		data, e := reader.Peek(ChunkBytes)
		if e != nil && e != io.EOF && e != bufio.ErrBufferFull {
			return offset, "", e
		}
		if len(data) == 0 {
			return offset, hex.EncodeToString(h.Sum(nil)), nil
		}
		n := len(data)
		if n == ChunkBytes {
			for n > 0 && !utf8.Valid(data[:n]) && len(data)-n < utf8.UTFMax {
				n--
			}
		}
		if n == 0 || !utf8.Valid(data[:n]) {
			return offset, "", ErrInvalid
		}
		if !retry {
			if _, err = tx.ExecContext(ctx, `INSERT INTO message_text VALUES(?,?,?,?,?,?)`, key.ChatID, key.Seq, kind, ordinal, offset, data[:n]); err != nil {
				return
			}
		}
		_, _ = h.Write(data[:n])
		offset += int64(n)
		ordinal++
		if _, err = reader.Discard(n); err != nil {
			return
		}
	}
}

func (s *Store) consumeImportPicture(ctx context.Context, source io.Reader, retry bool, created *[]string) (hash string, n int64, err error) {
	h := sha256.New()
	var output io.Writer = h
	var file *os.File
	dir := filepath.Join(s.root, "pictures")
	if !retry {
		if err = statefile.Directory(dir); err != nil {
			return
		}
		file, err = os.CreateTemp(dir, ".offline-picture-*")
		if err != nil {
			return
		}
		defer os.Remove(file.Name())
		output = io.MultiWriter(file, h)
	}
	n, err = io.CopyBuffer(output, &contextReader{ctx, source}, make([]byte, 32<<10))
	if file != nil {
		if err == nil {
			err = file.Sync()
		}
		err = errors.Join(err, file.Close())
	}
	if err != nil {
		return
	}
	hash = hex.EncodeToString(h.Sum(nil))
	if retry {
		// The receipt attests to the original operation, not to subsequent
		// lifecycle changes. A retry never restores an intentionally erased file.
		return hash, n, nil
	}
	target := filepath.Join(dir, hash)
	err = os.Link(file.Name(), target)
	if err == nil {
		*created = append(*created, target)
		return hash, n, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return
	}
	// A matching filename is not sufficient proof after an interrupted import.
	existing, e := os.Open(target)
	if e != nil {
		return hash, n, e
	}
	defer existing.Close()
	check := sha256.New()
	size, e := io.CopyBuffer(check, &contextReader{ctx, existing}, make([]byte, 32<<10))
	if e != nil {
		return hash, n, e
	}
	if size != n || hex.EncodeToString(check.Sum(nil)) != hash {
		return hash, n, fmt.Errorf("%w: picture content differs", ErrImportConflict)
	}
	return hash, n, nil
}
