package installlayout

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"studio/internal/programs"
)

// Trace is which set-aside copies in a program folder hold the bytes of the
// programs a backup captured. A copy that matches is interchangeable with the
// backed-up program, which is all a match can show. It cannot show that the
// copy belongs to the installation the backup was made for: two installations
// can set aside programs with identical bytes, and the copies carry their own
// timestamps and no record of which installation made them. The recovery
// authority is the verified backup. These copies are retained as well, so that
// an older copy is never removed while a recovery might want it, and over-
// retention of an identical copy is the safe error.
type Trace struct {
	// Copies are the file names of the set-aside copies with matching bytes.
	Copies []string `json:"copies"`
	// Unmatched are the captured programs for which no set-aside copy holds the
	// same bytes, such as a program the installation did not replace.
	Unmatched []string `json:"unmatched"`
}

// TraceRecoveryCopies finds the set-aside copies in programs that have the
// bytes of the programs a backup captured and carry a set-aside name of the
// same item. It reads the backup's record, which it checks first, and never
// changes anything. A match is not proof of membership in a generation.
func (a *Adapter) TraceRecoveryCopies(programsDir, snapshot string) (Trace, error) {
	var t Trace
	rec, err := a.readSnapshot(snapshot)
	if err != nil {
		return t, err
	}
	absent := map[string]bool{}
	for _, p := range rec.Absent {
		absent[p] = true
	}
	want := map[string]string{}
	for _, e := range rec.Inventory.Entries {
		if e.Kind == "file" {
			want[e.Path] = e.SHA256
		}
	}
	entries, err := os.ReadDir(programsDir)
	if err != nil {
		return t, err
	}
	for _, item := range rec.Items {
		if item.Kind != KindProgram || absent[item.InstallPath] {
			continue
		}
		file := filepath.Base(item.InstallPath)
		matched := false
		for _, e := range entries {
			name := e.Name()
			if !e.Type().IsRegular() || !(strings.HasPrefix(name, file+".old-") || strings.HasPrefix(name, file+".before-")) {
				continue
			}
			hash, err := hashFile(filepath.Join(programsDir, name))
			if err != nil {
				return t, err
			}
			if hash == want[item.InstallPath] {
				t.Copies = append(t.Copies, name)
				matched = true
			}
		}
		if !matched {
			t.Unmatched = append(t.Unmatched, item.Name)
		}
	}
	sort.Strings(t.Copies)
	sort.Strings(t.Unmatched)
	return t, nil
}

// HoldRecoveryCopies places the retention a recovery needs before anything is
// replaced: until the generation is released, no set-aside copy of any
// program in the layout is removed, including copies the replacement is about
// to make. Retaining only after the replacement would leave a gap in which an
// interruption could let a sweep remove what a recovery needs, so a transaction
// calls this first, then replaces, then PinRecoveryCopies, then
// programs.ReleaseHold. An interruption at any point leaves the hold, and
// everything stays retained. It requires proof of exclusive access.
func (a *Adapter) HoldRecoveryCopies(programsDir, generation string) error {
	if err := a.requireExclusion(); err != nil {
		return err
	}
	var names []string
	for _, item := range a.items {
		if item.Kind == KindProgram {
			names = append(names, item.Name)
		}
	}
	return programs.HoldSetAside(programsDir, generation, names)
}

// PinRecoveryCopies traces the matching set-aside copies and pins them for the
// recovery generation, so the sweep and the Settings page keep them until the
// generation is released with programs.UnpinSetAside. It returns the trace.
// A generation with no matching copy pins nothing and is not an error, because
// a first installation replaced nothing. It requires proof of exclusive access.
func (a *Adapter) PinRecoveryCopies(programsDir, snapshot, generation string) (Trace, error) {
	if err := a.requireExclusion(); err != nil {
		return Trace{}, err
	}
	t, err := a.TraceRecoveryCopies(programsDir, snapshot)
	if err != nil || len(t.Copies) == 0 {
		return t, err
	}
	return t, programs.PinSetAside(programsDir, generation, t.Copies)
}

// ForStore returns an adapter for one store folder, such as a profile. It
// backs up, restores and verifies the folder as one item with the same
// refusal of a damaged backup, so a program set and its store can be
// recovered as a pair with one mechanism. The folder must not be open for
// writing while it is copied; excluding writers is the installer's stage, not
// this adapter's. It returns the adapter and the folder to pass as its root.
func ForStore(storeDir string, opts ...Option) (*Adapter, string, error) {
	if !filepath.IsAbs(storeDir) {
		return nil, "", errors.New("the store folder must be an absolute path")
	}
	name := filepath.Base(storeDir)
	if name == "." || name == string(filepath.Separator) {
		return nil, "", fmt.Errorf("%q is not a folder that can be a store", storeDir)
	}
	a := &Adapter{
		platform: runtime.GOOS,
		copyTree: copyTree,
		items:    []Item{{Name: name, Kind: KindBundle, InstallPath: name}},
	}
	for _, opt := range opts {
		if err := opt(a); err != nil {
			return nil, "", err
		}
	}
	return a, filepath.Dir(storeDir), nil
}
