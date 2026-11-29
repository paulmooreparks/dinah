package localfs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"studio/internal/resource"
)

// Inspection is a bounded observation for a local write plan. Missing is an
// observed absent path, including an absent parent inside an existing root.
// Any permission, hidden-entry or link failure is an error, never Missing.
type Inspection struct {
	Missing   bool
	Directory bool
	Revision  string
	Text      bool
}

func (f Folder) Inspect(ctx context.Context, path string) (Inspection, error) {
	if err := ctx.Err(); err != nil {
		return Inspection{}, err
	}
	name, err := f.clean(path)
	if err != nil {
		return Inspection{}, err
	}
	root, err := os.OpenRoot(f.Root)
	if err != nil {
		return Inspection{}, errors.New("the local source is unavailable")
	}
	defer root.Close()
	var info os.FileInfo
	if name == "." {
		return Inspection{Directory: true}, nil
	}
	part := ""
	for _, segment := range strings.Split(name, string(filepath.Separator)) {
		if err := ctx.Err(); err != nil {
			return Inspection{}, err
		}
		part = filepath.Join(part, segment)
		info, err = root.Lstat(part)
		if errors.Is(err, os.ErrNotExist) {
			return Inspection{Missing: true}, nil
		}
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return Inspection{}, errors.New("the path cannot be inspected safely")
		}
		hidden, err := PathHidden(filepath.Join(f.Root, part))
		if err != nil || hidden {
			return Inspection{}, errors.New("hidden and system paths are unavailable")
		}
	}
	if info.IsDir() {
		return Inspection{Directory: true}, nil
	}
	if !info.Mode().IsRegular() || info.Size() > resource.MaxFile {
		return Inspection{}, errors.New("the existing file exceeds the inspection policy")
	}
	file, err := root.Open(name)
	if err != nil {
		return Inspection{}, errors.New("the existing file could not be inspected")
	}
	defer file.Close()
	b, err := io.ReadAll(io.LimitReader(file, resource.MaxFile+1))
	if err != nil || len(b) > resource.MaxFile {
		return Inspection{}, errors.New("the existing file could not be inspected within its limit")
	}
	if err := ctx.Err(); err != nil {
		return Inspection{}, err
	}
	sum := sha256.Sum256(b)
	return Inspection{Revision: hex.EncodeToString(sum[:]), Text: len(b) <= MaxText && utf8.Valid(b) && !bytes.ContainsRune(b, 0)}, nil
}
