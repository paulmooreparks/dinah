package foundation

import (
	"context"
	"os"
)

// WithHistorySegmentRead protects projection reads under one visible owner's
// exact segment fence without depending on the derived display table types.
func (s *Store) WithHistorySegmentRead(ctx context.Context, destination, source string, fence int64, read func(context.Context) error) error {
	if read == nil {
		return ErrInvalid
	}
	release, err := s.acquireHistoryRead(ctx, destination)
	if err != nil {
		return err
	}
	defer release()
	if err = s.AuthorizeHistorySegmentAtFence(ctx, destination, source, fence); err != nil {
		return err
	}
	ctx, expire := s.segmentHistoryContext(ctx, destination, source, fence)
	defer expire()
	return read(ctx)
}

// ReadHistoryTextAtFence holds the visible owner's admission lease through the
// bounded read. Deletion cannot release the final ownership reference mid-read.
// Synchronous export callbacks reuse the store-provided expiring read scope.
func (s *Store) ReadHistoryTextAtFence(ctx context.Context, destination string, key MessageKey, fence int64, kind string, offset int64) (TextRange, error) {
	release, leaseErr := s.acquireHistoryRead(ctx, destination)
	if leaseErr != nil {
		return TextRange{}, leaseErr
	}
	defer release()
	if err := s.AuthorizeHistoryMessageAtFence(ctx, destination, key, fence); err != nil {
		return TextRange{}, err
	}
	return s.readText(ctx, key, kind, offset, true)
}

func (s *Store) OpenHistoryPictureAtFence(ctx context.Context, destination string, key MessageKey, fence int64, hash string) (*os.File, error) {
	release, leaseErr := s.acquireHistoryRead(ctx, destination)
	if leaseErr != nil {
		return nil, leaseErr
	}
	defer release()
	if err := s.AuthorizeHistoryMessageAtFence(ctx, destination, key, fence); err != nil {
		return nil, err
	}
	return s.openPicture(ctx, key, hash, true)
}

func (s *Store) HistoryPicturesBeforeAtFence(ctx context.Context, destination string, key MessageKey, fence, before int64) ([]Picture, bool, error) {
	release, leaseErr := s.acquireHistoryRead(ctx, destination)
	if leaseErr != nil {
		return nil, false, leaseErr
	}
	defer release()
	if err := s.AuthorizeHistoryMessageAtFence(ctx, destination, key, fence); err != nil {
		return nil, false, err
	}
	return s.picturesBefore(ctx, key, before, true)
}

// HistoryProviderAtFence returns attribution for this exact owned message, not
// an openable chat identity or native-session authority.
func (s *Store) HistoryProviderAtFence(ctx context.Context, destination string, key MessageKey, fence int64) (ProviderSession, error) {
	release, leaseErr := s.acquireHistoryRead(ctx, destination)
	if leaseErr != nil {
		return ProviderSession{}, leaseErr
	}
	defer release()
	if err := s.AuthorizeHistoryMessageAtFence(ctx, destination, key, fence); err != nil {
		return ProviderSession{}, err
	}
	var p ProviderSession
	err := s.db.QueryRowContext(ctx, `SELECT p.id,p.chat_id,p.provider,p.native_id,p.model,p.options FROM messages m JOIN provider_sessions p ON p.id=m.session_id WHERE m.chat_id=? AND m.seq=?`, key.ChatID, key.Seq).Scan(&p.ID, &p.ChatID, &p.Provider, &p.NativeID, &p.Model, &p.Options)
	return p, err
}
