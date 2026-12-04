package foundation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"studio/internal/acp"
	"studio/internal/statefile"
)

type switchExport struct {
	path   string
	bytes  int64
	digest string
}

func handoffOwner(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}
func handoffPrefix(chat, session string) string {
	prefix := "handoff-" + handoffOwner(chat) + "-"
	if session != "" {
		prefix += handoffOwner(session) + "-"
	}
	return prefix
}

func (s *Store) createSwitchExport(ctx context.Context, c Chat, through int64, write func(context.Context, Chat, int64, io.Writer) error) (out switchExport, err error) {
	dir := filepath.Join(s.root, "history-exports")
	if err = statefile.Directory(dir); err != nil {
		return out, err
	}
	f, err := os.CreateTemp(dir, handoffPrefix(c.ID, "")+"*.md")
	if err != nil {
		return out, err
	}
	out.path = f.Name()
	defer func() {
		err = errors.Join(err, f.Close())
		if err != nil {
			err = errors.Join(err, os.Remove(out.path))
			out = switchExport{}
		}
	}()
	hash := sha256.New()
	if err = write(ctx, c, through, io.MultiWriter(f, hash)); err != nil {
		return out, err
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	if err = f.Sync(); err != nil {
		return out, err
	}
	info, err := f.Stat()
	if err != nil {
		return out, err
	}
	out.bytes, out.digest = info.Size(), hex.EncodeToString(hash.Sum(nil))
	return out, nil
}

func (s *Store) publishSwitchExport(file switchExport, chat, session string, through int64) (switchExport, error) {
	path := filepath.Join(s.root, "history-exports", handoffPrefix(chat, session)+fmt.Sprint(through)+".md")
	// Link publishes a closed immutable file without replacing an existing name.
	if err := os.Link(file.path, path); err != nil {
		return file, err
	}
	if err := os.Remove(file.path); err != nil {
		return file, errors.Join(err, os.Remove(path))
	}
	file.path = path
	return file, nil
}

func handoffResource(path string) (acp.ContentBlock, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return acp.ContentBlock{}, err
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	uri := url.URL{Scheme: "file", Path: p}
	return acp.ContentBlock{Type: "resource_link", URI: uri.String(), Name: filepath.Base(path), MimeType: "text/markdown"}, nil
}

// RemoveHandoffExports applies chat or provider-session erasure without an
// ownership registry. The names encode only hashes of their stable owners.
func (s *Store) RemoveHandoffExports(ctx context.Context, chat, session string) error {
	if chat == "" {
		return ErrInvalid
	}
	release := switchLocks.Lock(s.root + "\x00" + chat)
	defer release()
	path := filepath.Join(s.root, "history-exports")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("handoff export root must be a real directory")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return errors.New("handoff export root identity changed")
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	prefix := handoffPrefix(chat, session)
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		entries, err := dir.ReadDir(32)
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasPrefix(entry.Name(), prefix) && strings.HasSuffix(entry.Name(), ".md") {
				if e := root.Remove(entry.Name()); e != nil && !errors.Is(e, os.ErrNotExist) {
					return e
				}
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
