package hostintegration

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// maxFileBytes bounds the files a folder scope will hold, since each is kept
// whole so it can be put back. The scopes are shortcut and desktop-entry
// folders, whose files are a few kilobytes. A larger file is an error, so a
// scope pointed at the wrong folder fails loudly and does not copy a disk.
const maxFileBytes = 1 << 20

// scope is one watched place: a folder of files, or a registry key tree.
type scope interface {
	capture(name string, into Snapshot) error
	get(id ID) (Entry, bool, error)
	put(e Entry) error
	remove(id ID) error
}

// Host is a set of named scopes that can be captured and rolled back
// together. It implements Applier.
type Host struct{ scopes map[string]scope }

// NewHost returns an empty host. Add the scopes to watch.
func NewHost() *Host { return &Host{scopes: map[string]scope{}} }

// AddFolder watches every file under dir, to a depth that is not limited. The
// folder need not exist yet; a folder that does not exist has no files, and
// putting a file into it creates it.
func (h *Host) AddFolder(name, dir string) error {
	if name == "" || strings.ContainsAny(name, "|") {
		return errors.New("a scope needs a plain name")
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("the folder for scope %s must be an absolute path", name)
	}
	if _, dup := h.scopes[name]; dup {
		return fmt.Errorf("scope %s is already watched", name)
	}
	h.scopes[name] = &folderScope{dir: dir}
	return nil
}

// Scopes lists the watched scope names.
func (h *Host) Scopes() []string {
	var out []string
	for n := range h.scopes {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Capture observes every watched scope.
func (h *Host) Capture() (Snapshot, error) {
	snap := Snapshot{}
	for _, name := range h.Scopes() {
		if err := h.scopes[name].capture(name, snap); err != nil {
			return nil, fmt.Errorf("scope %s: %w", name, err)
		}
	}
	return snap, nil
}

func (h *Host) scopeOf(id ID) (scope, error) {
	s, ok := h.scopes[id.Scope]
	if !ok {
		return nil, fmt.Errorf("scope %q is not watched, so %s cannot be read or changed", id.Scope, id)
	}
	return s, nil
}

// Get implements Applier.
func (h *Host) Get(id ID) (Entry, bool, error) {
	s, err := h.scopeOf(id)
	if err != nil {
		return Entry{}, false, err
	}
	return s.get(id)
}

// Put implements Applier.
func (h *Host) Put(e Entry) error {
	s, err := h.scopeOf(e.ID)
	if err != nil {
		return err
	}
	return s.put(e)
}

// Delete implements Applier.
func (h *Host) Delete(id ID) error {
	s, err := h.scopeOf(id)
	if err != nil {
		return err
	}
	return s.remove(id)
}

// folderScope watches a folder of files.
type folderScope struct{ dir string }

func (f *folderScope) capture(name string, into Snapshot) error {
	if _, err := os.Stat(f.dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(f.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(f.dir, path)
		if err != nil {
			return err
		}
		e, err := f.read(ID{Scope: name, Kind: KindFile, Path: filepath.ToSlash(rel)})
		if err != nil {
			return err
		}
		into[e.ID] = e
		return nil
	})
}

func (f *folderScope) path(id ID) (string, error) {
	if id.Kind != KindFile {
		return "", fmt.Errorf("a folder scope holds files, not %s", id.Kind)
	}
	p := filepath.Join(f.dir, filepath.FromSlash(id.Path))
	rel, err := filepath.Rel(f.dir, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is outside the watched folder", id.Path)
	}
	return p, nil
}

func (f *folderScope) read(id ID) (Entry, error) {
	p, err := f.path(id)
	if err != nil {
		return Entry{}, err
	}
	info, err := os.Lstat(p)
	if err != nil {
		return Entry{}, err
	}
	if !info.Mode().IsRegular() {
		return Entry{}, fmt.Errorf("%s is not a regular file", id.Path)
	}
	if info.Size() > maxFileBytes {
		return Entry{}, fmt.Errorf("%s is %d bytes, more than the %d a watched folder may hold", id.Path, info.Size(), maxFileBytes)
	}
	data, err := os.ReadFile(p)
	return Entry{ID: id, Data: data}, err
}

func (f *folderScope) get(id ID) (Entry, bool, error) {
	e, err := f.read(id)
	if errors.Is(err, os.ErrNotExist) {
		return Entry{}, false, nil
	}
	return e, err == nil, err
}

// put writes the file beside its place and renames it in, so a reader never
// sees half a file and an interruption leaves either the old file or the new.
func (f *folderScope) put(e Entry) error {
	p, err := f.path(e.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".hostintegration-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(e.Data); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

func (f *folderScope) remove(id ID) error {
	p, err := f.path(id)
	if err != nil {
		return err
	}
	err = os.Remove(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
