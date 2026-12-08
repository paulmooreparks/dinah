package foundation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"studio/internal/statefile"
)

type Picture struct {
	Hash      string `json:"hash"`
	MediaType string `json:"mediaType"`
	Position  int64  `json:"position,string"`
}

// PicturesBefore joins the transcript's keyset cursor at a picture boundary.
func (s *Store) PicturesBefore(ctx context.Context, key MessageKey, before int64) ([]Picture, bool, error) {
	return s.picturesBefore(ctx, key, before, false)
}

func (s *Store) picturesBefore(ctx context.Context, key MessageKey, before int64, retained bool) ([]Picture, bool, error) {
	if !retained {
		if err := chatAvailable(ctx, s.db, key.ChatID); err != nil {
			return nil, false, err
		}
	}
	if before < 0 {
		before = 1<<63 - 1
	}
	rows, err := s.db.QueryContext(ctx, "SELECT picture_hash,media_type,position FROM message_pictures WHERE chat_id=? AND seq=? AND position<? ORDER BY position DESC LIMIT 33", key.ChatID, key.Seq, before)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []Picture{}
	more := false
	for rows.Next() {
		var p Picture
		if err = rows.Scan(&p.Hash, &p.MediaType, &p.Position); err != nil {
			return nil, false, err
		}
		if len(out) == 32 {
			more = true
			break
		}
		out = append(out, p)
	}
	slices.Reverse(out)
	return out, more, rows.Err()
}

func (s *Store) AddPicture(ctx context.Context, key MessageKey, media string, input io.Reader) (Picture, error) {
	out := Picture{MediaType: media}
	if err := chatWritable(ctx, s.db, key.ChatID); err != nil {
		return out, err
	}
	if len(media) > 128 || input == nil {
		return out, ErrInvalid
	}
	dir := filepath.Join(s.root, "pictures")
	if err := statefile.Directory(dir); err != nil {
		return out, err
	}
	file, err := os.CreateTemp(dir, ".picture-*")
	if err != nil {
		return out, err
	}
	defer os.Remove(file.Name())
	if err = file.Chmod(0600); err != nil {
		file.Close()
		return out, err
	}
	digest := sha256.New()
	_, err = io.CopyBuffer(io.MultiWriter(file, digest), &contextReader{ctx, input}, make([]byte, 32<<10))
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil {
		return out, err
	}
	out.Hash = hex.EncodeToString(digest.Sum(nil))
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err = chatWritable(ctx, tx, key.ChatID); err != nil {
		return out, err
	}
	var complete bool
	if err = tx.QueryRowContext(ctx, "SELECT complete FROM messages WHERE chat_id=? AND seq=?", key.ChatID, key.Seq).Scan(&complete); err != nil {
		return out, err
	}
	if complete {
		return out, errors.New("completed message is immutable")
	}
	target := filepath.Join(dir, out.Hash)
	// Publish under the immediate write transaction, shared with last-reference cleanup.
	if err = os.Link(file.Name(), target); err != nil && !errors.Is(err, os.ErrExist) {
		return out, err
	}
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(max(position)+1,0) FROM message_pictures WHERE chat_id=? AND seq=?", key.ChatID, key.Seq).Scan(&out.Position); err != nil {
		return out, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO message_pictures VALUES(?,?,?,?,?)", key.ChatID, key.Seq, out.Hash, media, out.Position)
	if err != nil {
		return out, err
	}
	return out, s.commitDisplayRaw(ctx, tx, key)
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
func (s *Store) Pictures(ctx context.Context, key MessageKey, after int64) ([]Picture, error) {
	return s.pictures(ctx, key, after, false)
}

func (s *Store) pictures(ctx context.Context, key MessageKey, after int64, retained bool) ([]Picture, error) {
	if !retained {
		if err := chatAvailable(ctx, s.db, key.ChatID); err != nil {
			return nil, err
		}
	}
	return picturesQuery(ctx, s.db, key, after)
}

func picturesQuery(ctx context.Context, q readQueryer, key MessageKey, after int64) ([]Picture, error) {
	rows, err := q.QueryContext(ctx, "SELECT picture_hash,media_type,position FROM message_pictures WHERE chat_id=? AND seq=? AND position>? ORDER BY position LIMIT 32", key.ChatID, key.Seq, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Picture{}
	for rows.Next() {
		var p Picture
		if err = rows.Scan(&p.Hash, &p.MediaType, &p.Position); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) OpenPicture(ctx context.Context, key MessageKey, hash string) (*os.File, error) {
	return s.openPicture(ctx, key, hash, false)
}

func (s *Store) openPicture(ctx context.Context, key MessageKey, hash string, retained bool) (*os.File, error) {
	if !retained {
		if err := chatAvailable(ctx, s.db, key.ChatID); err != nil {
			return nil, err
		}
	}
	return s.openPictureQuery(ctx, s.db, key, hash)
}

func (s *Store) openPictureQuery(ctx context.Context, q chatQueryer, key MessageKey, hash string) (*os.File, error) {
	if len(hash) != 64 {
		return nil, ErrInvalid
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return nil, ErrInvalid
	}
	var present int
	if err := q.QueryRowContext(ctx, "SELECT count(*) FROM message_pictures WHERE chat_id=? AND seq=? AND picture_hash=?", key.ChatID, key.Seq, hash).Scan(&present); err != nil {
		return nil, err
	}
	if present == 0 {
		return nil, os.ErrNotExist
	}
	return os.Open(filepath.Join(s.root, "pictures", hash))
}
