package foundation

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"sync/atomic"
)

// HistoryMessageReader is valid only during its synchronous visit callback.
// Callbacks use these methods rather than reacquiring the destination serializer.
type HistoryMessageReader struct {
	Message  Message
	Provider ProviderSession
	store    *Store
	ctx      context.Context
	active   *atomic.Bool
	key      MessageKey
}

func (r *HistoryMessageReader) valid() error {
	if r == nil || r.active == nil || !r.active.Load() {
		return ErrInvalid
	}
	return r.ctx.Err()
}
func (r *HistoryMessageReader) WriteText(kind string, w io.Writer) error {
	if err := r.valid(); err != nil {
		return err
	}
	return r.store.writeText(r.ctx, r.key, kind, w, true)
}
func (r *HistoryMessageReader) ContentKinds() ([]string, error) {
	if err := r.valid(); err != nil {
		return nil, err
	}
	return r.store.contentKinds(r.ctx, r.key, true)
}
func (r *HistoryMessageReader) PicturesBefore(before int64) ([]Picture, bool, error) {
	if err := r.valid(); err != nil {
		return nil, false, err
	}
	return r.store.picturesBefore(r.ctx, r.key, before, true)
}
func (r *HistoryMessageReader) OpenPicture(hash string) (*os.File, error) {
	if err := r.valid(); err != nil {
		return nil, err
	}
	return r.store.openPicture(r.ctx, r.key, hash, true)
}

func (r *HistoryMessageReader) Pictures(after int64) ([]Picture, error) {
	if err := r.valid(); err != nil {
		return nil, err
	}
	return r.store.pictures(r.ctx, r.key, after, true)
}

func (r *HistoryMessageReader) FieldBytes(kind string) (int64, error) {
	if err := r.valid(); err != nil {
		return 0, err
	}
	var bytes int64
	err := r.store.db.QueryRowContext(r.ctx, "SELECT start_byte+length(bytes) FROM message_text WHERE chat_id=? AND seq=? AND kind=? ORDER BY chunk_no DESC LIMIT 1", r.key.ChatID, r.key.Seq, kind).Scan(&bytes)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return bytes, err
}

// StreamHistory visits bounded metadata batches in resolver order, preserving
// original keys and attribution. It holds no SQL cursor during a callback.
func (s *Store) StreamHistory(ctx context.Context, destination string, through int64, visit func(HistorySegment, *HistoryMessageReader) error) error {
	if err := wholeHistoryScopeAllowed(ctx); err != nil {
		return err
	}
	if visit == nil {
		return ErrInvalid
	}
	release, err := s.acquireHistoryRead(ctx, destination)
	if err != nil {
		return err
	}
	defer release()
	segments, err := s.HistorySegments(ctx, destination, through)
	if err != nil {
		return err
	}
	for _, segment := range segments {
		if segment.Through == 0 {
			continue
		}
		err = s.walkMessageRange(ctx, segment.ChatID, 0, segment.Through, func(m Message) error {
			var provider ProviderSession
			if e := s.db.QueryRowContext(ctx, "SELECT id,chat_id,provider,native_id,model,options FROM provider_sessions WHERE id=? AND chat_id=?", m.SessionID, m.ChatID).Scan(&provider.ID, &provider.ChatID, &provider.Provider, &provider.NativeID, &provider.Model, &provider.Options); e != nil {
				return e
			}
			var active atomic.Bool
			active.Store(true)
			defer active.Store(false)
			return visit(segment, &HistoryMessageReader{Message: m, Provider: provider, store: s, ctx: ctx, active: &active, key: m.MessageKey})
		}, true)
		if err != nil {
			return err
		}
	}
	return nil
}
