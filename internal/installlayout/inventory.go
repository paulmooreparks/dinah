// Package installlayout describes, copies and compares the programs an
// installation places, on every platform. Its inventory lists every entry
// under a folder with the facts a recovery has to restore, and compares two
// such lists. The installer's stages and the packaged-installer rehearsal
// both use it, so the recovered programs are checked in one way: they are the
// programs that were there before an installation, and a macOS application
// bundle is still whole.
package installlayout

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Entry is one item in an inventory. Paths are relative to the folder and use
// forward slashes on every system, so an inventory made on one system can be
// compared with one made on another.
type Entry struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"` // "file", "dir" or "symlink"
	Mode   string `json:"mode,omitempty"`
	Size   int64  `json:"size,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Target string `json:"target,omitempty"`
}

// Inventory is the whole list, sorted by path.
type Inventory struct {
	Version  int     `json:"version"`
	Platform string  `json:"platform"`
	Entries  []Entry `json:"entries"`
}

// Take lists root. Symbolic links are recorded as links and never followed,
// so a bundle that contains a link is inventoried as it is, and a link that
// points outside the folder cannot pull foreign files into the inventory.
// Permission bits are recorded where the system has them; on Windows the bits
// are not meaningful and are left out, so a Windows inventory compares
// content and structure only.
func Take(root string) (Inventory, error) {
	inv := Inventory{Version: 1, Platform: runtime.GOOS}
	info, err := os.Lstat(root)
	if err != nil {
		return inv, err
	}
	if !info.IsDir() {
		return inv, errors.New("the inventory root must be a folder")
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		entry, err := describe(path, filepath.ToSlash(rel), fi)
		if err != nil {
			return err
		}
		inv.Entries = append(inv.Entries, entry)
		return nil
	})
	if err != nil {
		return inv, err
	}
	sort.Slice(inv.Entries, func(i, j int) bool { return inv.Entries[i].Path < inv.Entries[j].Path })
	return inv, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Difference is one disagreement between two inventories.
type Difference struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Compare lists every disagreement between a before and an after inventory:
// an entry that is missing, added, of another kind, or changed in content,
// target or permission bits. Permission bits are compared only when both
// inventories recorded them.
func Compare(before, after Inventory) []Difference {
	var out []Difference
	index := func(inv Inventory) map[string]Entry {
		m := make(map[string]Entry, len(inv.Entries))
		for _, e := range inv.Entries {
			m[e.Path] = e
		}
		return m
	}
	b, a := index(before), index(after)
	for path, be := range b {
		ae, ok := a[path]
		switch {
		case !ok:
			out = append(out, Difference{path, "missing after"})
		case ae.Kind != be.Kind:
			out = append(out, Difference{path, fmt.Sprintf("kind changed from %s to %s", be.Kind, ae.Kind)})
		case be.Kind == "file" && (ae.SHA256 != be.SHA256 || ae.Size != be.Size):
			out = append(out, Difference{path, "content changed"})
		case be.Kind == "symlink" && ae.Target != be.Target:
			out = append(out, Difference{path, "link target changed"})
		case be.Mode != "" && ae.Mode != "" && be.Mode != ae.Mode:
			out = append(out, Difference{path, fmt.Sprintf("permission bits changed from %s to %s", be.Mode, ae.Mode)})
		}
	}
	for path := range a {
		if _, ok := b[path]; !ok {
			out = append(out, Difference{path, "added after"})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// Load reads an inventory file.
func Load(path string) (Inventory, error) {
	var inv Inventory
	raw, err := os.ReadFile(path)
	if err != nil {
		return inv, err
	}
	if err = json.Unmarshal(raw, &inv); err != nil {
		return inv, err
	}
	if inv.Version != 1 {
		return inv, fmt.Errorf("inventory version %d is not supported", inv.Version)
	}
	return inv, nil
}

func (i Inventory) String() string {
	var b strings.Builder
	for _, e := range i.Entries {
		fmt.Fprintf(&b, "%s %s %s\n", e.Kind, e.Path, e.SHA256)
	}
	return b.String()
}

// Digest is a short identity for an inventory: the SHA-256 of its canonical
// JSON form. Two inventories with the same digest list the same entries, so a
// receipt can name a verified program set by this one value. The platform
// that took the inventory is part of it, because permission bits are recorded
// on some systems and not on others.
func (i Inventory) Digest() string {
	data, err := json.Marshal(i)
	if err != nil {
		// An Inventory holds only strings and numbers, so this cannot happen.
		panic(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// describe makes the entry for one path whose Lstat result is fi. It is the
// single place that decides what an entry records, so a folder walk and a
// lone file are described the same way.
func describe(path, rel string, fi fs.FileInfo) (Entry, error) {
	entry := Entry{Path: rel}
	if runtime.GOOS != "windows" {
		entry.Mode = fmt.Sprintf("%04o", fi.Mode().Perm())
	}
	var err error
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		entry.Kind = "symlink"
		if entry.Target, err = os.Readlink(path); err != nil {
			return entry, err
		}
		entry.Target = filepath.ToSlash(entry.Target)
	case fi.IsDir():
		entry.Kind = "dir"
	case fi.Mode().IsRegular():
		entry.Kind = "file"
		entry.Size = fi.Size()
		if entry.SHA256, err = hashFile(path); err != nil {
			return entry, err
		}
	default:
		return entry, fmt.Errorf("%s is neither a file, a folder nor a link", rel)
	}
	return entry, nil
}
