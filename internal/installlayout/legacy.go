package installlayout

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// An earlier layout installed the programs in the product's home folder's bin,
// and an installation moves them, and the copies earlier updates set aside
// there, into the program folder. That move changes a second place. A
// recovery that put back only the program folder would leave the programs in
// neither place, or in the new one and not the old. A layout therefore either
// covers the legacy folder, so a snapshot captures it and a restore puts it
// back, or the installation is refused before anything is changed.

// ErrLegacyUncovered is returned when programs are found in a legacy folder
// that the layout was not told to cover.
var ErrLegacyUncovered = errors.New("programs are in the earlier home folder's bin, which this layout does not cover, so a recovery could not restore both places")

// WithLegacyFolder makes the layout cover the earlier home folder's bin. The
// programs of the layout and their set-aside copies found there are captured
// by Snapshot, and so are the further files given, such as a notices file the
// installation also moves.
func WithLegacyFolder(dir string, alsoFiles ...string) Option {
	return func(a *Adapter) error {
		if !filepath.IsAbs(dir) {
			return fmt.Errorf("the legacy folder %q must be an absolute path", dir)
		}
		for _, f := range alsoFiles {
			if f == "" || filepath.Base(f) != f || strings.ContainsAny(f, `/\:`) {
				return fmt.Errorf("%q is not a file name", f)
			}
		}
		a.legacy, a.legacyAlso = dir, alsoFiles
		return nil
	}
}

// movable lists the files in dir that an installation would move: the layout's
// programs by file name, their set-aside copies, and the extra files given.
func (a *Adapter) movable(dir string, extra []string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, item := range a.items {
		if item.Kind == KindProgram {
			files = append(files, filepath.Base(item.InstallPath))
		}
	}
	files = append(files, extra...)
	var out []string
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		name := e.Name()
		// The move matches names without regard to case and also takes a program's
		// unfinished ".new" leftover, so a capture that is to put back everything the
		// move takes must match the same way.
		for _, f := range files {
			if strings.EqualFold(name, f) || hasPrefixFold(name, f+".old-") || hasPrefixFold(name, f+".before-") || strings.EqualFold(name, f+".new") {
				out = append(out, name)
				break
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// snapshotItems is the layout's items plus the files found in the legacy
// folder it covers, so the backup's record lists exactly what was captured.
func (a *Adapter) snapshotItems() ([]Item, error) {
	items := a.ProgramSet()
	if a.legacy == "" {
		return items, nil
	}
	names, err := a.movable(a.legacy, a.legacyAlso)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		items = append(items, Item{Name: name, Kind: KindLegacy, InstallPath: "legacy/" + name, Location: filepath.Join(a.legacy, name)})
	}
	return items, nil
}

// RefuseUncoveredLegacy returns ErrLegacyUncovered, naming the files, when the
// legacy folder holds programs of this layout and the layout does not cover
// that folder. A transaction calls it before it changes anything, so an
// installation over an earlier layout is either fully recoverable or does not
// start. A folder that does not exist, or holds none of the layout's programs,
// is not a problem.
func (a *Adapter) RefuseUncoveredLegacy(legacyDir string) error {
	if a.legacy != "" && filepath.Clean(a.legacy) == filepath.Clean(legacyDir) {
		return nil
	}
	found, err := a.movable(legacyDir, nil)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrLegacyUncovered, strings.Join(found, ", "))
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}
