package foundation

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func (s *Store) removeChatExports(ctx context.Context, id string) error {
	for {
		if err := s.RemoveHandoffExports(ctx, id, ""); err != nil {
			return err
		}
		more, err := s.hasChatExports(ctx, id)
		if err != nil {
			return err
		}
		if !more {
			return nil
		}
	}
}

func (s *Store) hasChatExports(ctx context.Context, id string) (bool, error) {
	path := filepath.Join(s.root, "history-exports")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return false, errors.New("handoff export root must be a real directory")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return false, err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil {
		return false, err
	}
	if !os.SameFile(info, opened) {
		return false, errors.New("handoff export root identity changed")
	}
	dir, err := root.Open(".")
	if err != nil {
		return false, err
	}
	defer dir.Close()
	for {
		if err = ctx.Err(); err != nil {
			return false, err
		}
		entries, readErr := dir.ReadDir(32)
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasPrefix(entry.Name(), handoffPrefix(id, "")) && strings.HasSuffix(entry.Name(), ".md") {
				return true, nil
			}
		}
		if readErr == io.EOF {
			return false, nil
		}
		if readErr != nil {
			return false, readErr
		}
	}
}

func (s *Store) removeUnreferencedPictures(ctx context.Context) error {
	path := filepath.Join(s.root, "pictures")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("picture root must be a real directory")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(info, opened) {
		return errors.New("picture root identity changed")
	}
	// A second pass after removals avoids depending on enumeration under mutation.
	for {
		removed, err := s.removePicturePass(ctx, root)
		if err != nil {
			return err
		}
		if removed == 0 {
			return nil
		}
	}
}

func (s *Store) removePicturePass(ctx context.Context, root *os.Root) (int, error) {
	dir, err := root.Open(".")
	if err != nil {
		return 0, err
	}
	defer dir.Close()
	removed := 0
	for {
		if err = ctx.Err(); err != nil {
			return removed, err
		}
		entries, readErr := dir.ReadDir(32)
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || len(name) != 64 || name != strings.ToLower(name) {
				continue
			}
			if _, err = hex.DecodeString(name); err != nil {
				continue
			}
			didRemove, err := s.removePictureIfUnreferenced(ctx, root, name)
			if err != nil {
				return removed, err
			}
			if didRemove {
				removed++
			}
		}
		if readErr == io.EOF {
			return removed, nil
		}
		if readErr != nil {
			return removed, readErr
		}
	}
}

func (s *Store) removePictureIfUnreferenced(ctx context.Context, root *os.Root, hash string) (bool, error) {
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var referenced bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM message_pictures WHERE picture_hash=? LIMIT 1)", hash).Scan(&referenced); err != nil {
		return false, err
	}
	if referenced {
		return false, tx.Commit()
	}
	err = root.Remove(hash)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return true, tx.Commit()
}
