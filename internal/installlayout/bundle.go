package installlayout

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// This file holds what is particular to the macOS layout, where the whole
// installation is one signed application bundle. The bundle is installed in the
// person's Applications folder, the command line and the relay are packaged
// inside it before it is signed, it is replaced and restored as one unit, and
// recovery copies are kept under the person's Application Support folder.
// Apple's guidance is that a signed bundle is read-only afterwards, which is why
// nothing is ever added to one.

// BundleRecoveryFolder is the folder, under the person's Application Support
// folder, where recovery copies of the bundle are kept, named for the bundle's
// identifier as Apple's file system guide describes. home is the person's home
// folder, passed in so a rehearsal can use an invented one. wantID is the
// identifier the product is expected to have, supplied by the caller from the
// product's own configuration. A bundle whose property list says anything else
// is refused, so a stray or substituted bundle cannot choose the folder. The
// folder is not created.
func BundleRecoveryFolder(bundle, home, wantID string) (string, error) {
	if !filepath.IsAbs(home) {
		return "", errors.New("the home folder must be an absolute path")
	}
	if !plainName(wantID) {
		return "", errors.New("the expected bundle identifier is not a plain name")
	}
	id, err := plistString(bundle, "CFBundleIdentifier")
	if err != nil {
		return "", fmt.Errorf("the bundle's identifier is needed to name its recovery folder: %w", err)
	}
	if id != wantID {
		return "", fmt.Errorf("the bundle's identifier is %q and this product's is %q, so no recovery folder is named for it", id, wantID)
	}
	root := filepath.Join(home, "Library", "Application Support")
	folder := filepath.Join(root, id, "recovery")
	// The folder must stay inside the Application Support folder as it resolves
	// on disk, so a link planted along the way cannot move recovery copies out.
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		if cut, err := resolveExisting(folder); err == nil {
			if rel, err := filepath.Rel(resolved, cut); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return "", fmt.Errorf("the recovery folder %s resolves outside %s", folder, root)
			}
		} else {
			return "", err
		}
	}
	return folder, nil
}

// resolveExisting resolves the longest existing prefix of path through links and
// appends the part that does not exist yet.
func resolveExisting(path string) (string, error) {
	var tail []string
	cur := path
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", err
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

func plainName(s string) bool {
	return s != "" && s != "." && s != ".." && filepath.Base(s) == s && !strings.ContainsAny(s, `/\:`)
}

// InstalledCLIPath is the path of the command line inside the bundle installed
// under programsDir. It is read from the layout and checked to exist, to be a
// file and, where the system has execute bits, to be executable, since it is the
// path the person is shown.
func (a *Adapter) InstalledCLIPath(programsDir string) (string, error) {
	for _, item := range a.items {
		if item.Kind != KindBundle {
			continue
		}
		path := filepath.Join(where(item, programsDir, true), "Contents", "MacOS", a.command)
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("%s is not a file", path)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			return "", fmt.Errorf("%s is not executable", path)
		}
		return path, nil
	}
	return "", errors.New("this layout has no application bundle, so it has no command line inside one")
}

// CLINote is what an installer tells the person about the installed command
// line. It says the path and what the person can do, and it makes no change to
// any shell setting, since an installer for anyone must not edit a person's
// shell files unasked.
func CLINote(path string) string {
	return fmt.Sprintf("The command line is installed at %s. To use it from a shell, add %s to your PATH. This installation does not change your shell settings.", path, filepath.Dir(path))
}

// bundleJournal is the record of one bundle replacement. It is written before
// anything is changed. It holds one transaction identifier and whether a bundle
// was installed when the replacement began. Both working names are derived from
// the identifier and the bundle's own path, never read from the record, so a
// record cannot point cleanup at any other path.
type bundleJournal struct {
	Marker      string `json:"marker"`
	Dst         string `json:"dst"`
	Token       string `json:"token"`
	HadPrevious bool   `json:"hadPrevious"`
}

const journalMarker = "dinah-bundle-replacement-v2"

func journalPath(dst string) string { return dst + ".replacement" }

// names derives the copy's and the moved-aside bundle's paths from the
// transaction identifier, which must be sixteen lower-case hexadecimal digits.
func (j bundleJournal) names() (staged, aside string, err error) {
	if len(j.Token) != 16 {
		return "", "", errors.New("the replacement record has no valid transaction identifier")
	}
	if _, err := hex.DecodeString(j.Token); err != nil || j.Token != strings.ToLower(j.Token) {
		return "", "", errors.New("the replacement record has no valid transaction identifier")
	}
	return j.Dst + ".installing-" + j.Token, j.Dst + ".replaced-" + j.Token, nil
}

func writeJournal(dst string, j bundleJournal) error {
	data, err := json.Marshal(j)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(journalPath(dst), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// present reports whether something exists at path. An error other than
// absence is returned and never read as absence, since a path that cannot be
// examined is not known to be missing.
func present(path string) (bool, error) {
	_, err := os.Lstat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// reconcileBundleJournal finishes what an interrupted replacement left, using
// only the paths derived from its record. A record that is not ours, or whose
// bundle path or identifier does not match, is refused and nothing is removed.
// Which states are expected depends on whether a bundle was installed when the
// replacement began, and any other combination is reported and left alone.
func (a *Adapter) reconcileBundleJournal(dst string) error {
	data, err := os.ReadFile(journalPath(dst))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var j bundleJournal
	if err := json.Unmarshal(data, &j); err != nil || j.Marker != journalMarker || j.Dst != dst {
		return fmt.Errorf("%s is not this installer's record of a replacement, so it was left alone", journalPath(dst))
	}
	stagedPath, asidePath, err := j.names()
	if err != nil {
		return fmt.Errorf("%s: %w, so nothing was removed", journalPath(dst), err)
	}
	staged, err := present(stagedPath)
	if err != nil {
		return err
	}
	aside, err := present(asidePath)
	if err != nil {
		return err
	}
	live, err := present(dst)
	if err != nil {
		return err
	}
	unexpected := func() error {
		return fmt.Errorf("an interrupted replacement of %s left a state that was not expected (previous bundle installed at the start %v, copy %v, previous bundle aside %v, bundle in place %v), so nothing was changed", dst, j.HadPrevious, staged, aside, live)
	}
	removeStaged := func() error {
		if !staged {
			return nil
		}
		if err := a.removeAll(stagedPath); err != nil {
			return fmt.Errorf("the unfinished copy at %s could not be removed, so the replacement record was kept: %w", stagedPath, err)
		}
		return nil
	}
	restore := func() error {
		if err := os.Rename(asidePath, dst); err != nil {
			return fmt.Errorf("an interrupted replacement left no bundle at %s and the previous bundle at %s could not be moved back, so both were kept: %w", dst, asidePath, err)
		}
		return nil
	}
	if !j.HadPrevious {
		// A first installation never moves anything aside.
		if aside {
			return unexpected()
		}
		if err := removeStaged(); err != nil {
			return err
		}
		return os.Remove(journalPath(dst))
	}
	switch {
	case staged && live && !aside:
		// Nothing was moved. The unfinished copy is removed.
		if err := removeStaged(); err != nil {
			return err
		}
	case staged && !live && aside:
		// The previous bundle was moved aside and the new one never reached its place.
		if err := restore(); err != nil {
			return err
		}
		if err := removeStaged(); err != nil {
			return err
		}
	case !staged && live && aside:
		// The new bundle reached its place and only the previous one remains aside.
		if err := a.removeAll(asidePath); err != nil {
			return fmt.Errorf("the previous bundle at %s could not be removed, so the replacement record was kept: %w", asidePath, err)
		}
	case !staged && !live && aside:
		if err := restore(); err != nil {
			return err
		}
	case !staged && live && !aside:
		// The replacement finished and only its record remains.
	default:
		// The previous bundle is missing with no copy of it aside, or the paths
		// are in a combination this installer never produces.
		return unexpected()
	}
	return os.Remove(journalPath(dst))
}

func randomToken() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// InstallBundle replaces the installed bundle with src as one unit. An earlier
// interrupted replacement is first reconciled from its own record. The new
// bundle is copied to a path this call derives from a fresh transaction
// identifier, and when a signature check exists on this system it must pass on
// that copy before anything is changed. Only then is the installed bundle moved
// aside and the new one renamed into place, and the moved-aside bundle removed.
// A failure before that point leaves the installed bundle as it was. A failed
// rename back is reported with the place the previous bundle was kept, and a
// copy that cannot be removed keeps the record. Two renames cannot be one step,
// so a process stopped between them leaves no bundle at the installed place, a
// record of what it did, and the previous bundle beside it, which the next call
// or the recovery from the backup restores. No path that this call did not
// create is ever removed. It requires proof of exclusive access.
func (a *Adapter) InstallBundle(src, programsDir string) error {
	if err := a.requireExclusion(); err != nil {
		return err
	}
	var bundle *Item
	for i := range a.items {
		if a.items[i].Kind == KindBundle {
			bundle = &a.items[i]
		}
	}
	if bundle == nil {
		return errors.New("this layout has no application bundle to replace")
	}
	dst := where(*bundle, programsDir, true)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := a.reconcileBundleJournal(dst); err != nil {
		return err
	}
	token, err := randomToken()
	if err != nil {
		return err
	}
	had, err := present(dst)
	if err != nil {
		return err
	}
	j := bundleJournal{Marker: journalMarker, Dst: dst, Token: token, HadPrevious: had}
	stagedPath, asidePath, err := j.names()
	if err != nil {
		return err
	}
	for _, p := range []string{stagedPath, asidePath} {
		taken, err := present(p)
		if err != nil {
			return err
		}
		if taken {
			return errors.New("a path chosen for the replacement already exists, so nothing was changed")
		}
	}
	if err := writeJournal(dst, j); err != nil {
		return fmt.Errorf("the replacement could not be recorded, so nothing was changed: %w", err)
	}
	fail := func(err error) error {
		// The copy is ours, so it is removed. The record stays when it cannot be.
		if e := a.removeAll(stagedPath); e != nil {
			return fmt.Errorf("%w; the copy at %s could not be removed, so the replacement record was kept: %v", err, stagedPath, e)
		}
		if e := os.Remove(journalPath(dst)); e != nil {
			return fmt.Errorf("%w; the replacement record could not be removed: %v", err, e)
		}
		return err
	}
	if err := a.copyTree(src, stagedPath); err != nil {
		return fail(fmt.Errorf("copying the new bundle: %w", err))
	}
	if a.signature != nil {
		if err := a.signature(stagedPath); err != nil {
			return fail(fmt.Errorf("the new bundle does not pass its signature check, so the installed bundle was not changed: %w", err))
		}
	}
	if had {
		if err := os.Rename(dst, asidePath); err != nil {
			return fail(err)
		}
	}
	if a.betweenRenames != nil {
		a.betweenRenames(stagedPath, dst)
	}
	if err := os.Rename(stagedPath, dst); err != nil {
		// Put the previous bundle back, and say where it is if that fails.
		if had {
			if e := os.Rename(asidePath, dst); e != nil {
				return fmt.Errorf("installing the new bundle failed (%v) and the previous bundle could not be moved back from %s, so it was kept there and the replacement record was kept: %w", err, asidePath, e)
			}
		}
		return fail(err)
	}
	if had {
		if err := a.removeAll(asidePath); err != nil {
			return fmt.Errorf("the new bundle is installed, but the previous bundle at %s could not be removed, so the replacement record was kept: %w", asidePath, err)
		}
	}
	return os.Remove(journalPath(dst))
}

// removeAll removes a path this installer created. The test seam lets a test
// make a removal fail, which no portable file operation does on demand.
func (a *Adapter) removeAll(path string) error {
	if a.remove != nil {
		return a.remove(path)
	}
	return os.RemoveAll(path)
}
