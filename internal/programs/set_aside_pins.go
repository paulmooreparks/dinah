package programs

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A conversion that replaces the programs and the store as a pair has to be
// able to put the matched previous programs back until the conversion is known
// to have worked. Those programs are the set-aside copies the installation
// left, and the sweep and the Settings page would otherwise remove every copy
// but the newest of each program. A pin names the copies one recovery
// generation depends on, and the service never removes a pinned copy, by sweep
// or by a person's selection, until the generation is released.
//
// The pins are one small file beside the programs, so every service made for
// that folder honors them without being handed them: the installer's last
// step, the window's sweep at start and the Settings page all read the same
// file. A pin file that cannot be read stops all removal, because guessing
// that nothing is pinned could remove the copies a recovery needs.

// pinsFile is the file name of the pins, beside the programs. It does not
// match any program's set-aside copy pattern, so it is never listed or swept.
const pinsFile = ".recovery-pins.json"

type pinRecord struct {
	Version     int                 `json:"version"`
	Generations map[string][]string `json:"generations"`
	// Holds protect every set-aside copy of the named programs, whatever its
	// age, for a generation that has not yet replaced them. A recovery must
	// have its retention in place before anything is replaced, and the copies
	// do not exist until then, so a hold is placed first and is replaced by
	// pins of the exact copies once the replacement has made them.
	Holds map[string][]string `json:"holds,omitempty"`
}

func readPins(bin string) (pinRecord, error) {
	rec := pinRecord{Version: 1, Generations: map[string][]string{}, Holds: map[string][]string{}}
	raw, err := os.ReadFile(filepath.Join(bin, pinsFile))
	if errors.Is(err, os.ErrNotExist) {
		return rec, nil
	}
	if err != nil {
		return rec, fmt.Errorf("the recovery pins cannot be read, so no set-aside copy is removed: %w", err)
	}
	if err = json.Unmarshal(raw, &rec); err != nil || rec.Version != 1 || rec.Generations == nil {
		return rec, errors.New("the recovery pins are damaged, so no set-aside copy is removed")
	}
	if rec.Holds == nil {
		rec.Holds = map[string][]string{}
	}
	return rec, nil
}

func writePins(bin string, rec pinRecord) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(bin, ".recovery-pins-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(append(data, '\n')); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(bin, pinsFile))
}

// PinSetAside records that the named copies in bin are needed to recover the
// given generation. Each name is a plain file name of a copy that exists now.
// Pinning the same copy for two generations is allowed; it is released only
// when both are.
func PinSetAside(bin, generation string, names []string) error {
	if generation == "" || strings.ContainsAny(generation, "\x00\r\n") || len(generation) > 128 {
		return errors.New("a recovery generation needs a short plain identifier")
	}
	if len(names) == 0 {
		return errors.New("a pin names at least one copy")
	}
	cleanupMu.Lock()
	defer cleanupMu.Unlock()
	rec, err := readPins(bin)
	if err != nil {
		return err
	}
	for _, name := range names {
		if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\:`) || name == pinsFile {
			return fmt.Errorf("%q is not a plain copy name", name)
		}
		info, err := os.Lstat(filepath.Join(bin, name))
		if err != nil {
			return fmt.Errorf("cannot pin %s: %w", name, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("cannot pin %s: it is not a regular file", name)
		}
	}
	merged := map[string]bool{}
	for _, name := range rec.Generations[generation] {
		merged[name] = true
	}
	for _, name := range names {
		merged[name] = true
	}
	list := make([]string, 0, len(merged))
	for name := range merged {
		list = append(list, name)
	}
	sort.Strings(list)
	rec.Generations[generation] = list
	return writePins(bin, rec)
}

// UnpinSetAside releases a recovery generation. Copies that no other
// generation pins become ordinary set-aside copies again, subject to the usual
// rules. Releasing a generation that is not pinned is not an error.
func UnpinSetAside(bin, generation string) error {
	cleanupMu.Lock()
	defer cleanupMu.Unlock()
	rec, err := readPins(bin)
	if err != nil {
		return err
	}
	_, pinned := rec.Generations[generation]
	_, held := rec.Holds[generation]
	if !pinned && !held {
		return nil
	}
	delete(rec.Generations, generation)
	delete(rec.Holds, generation)
	return storeOrRemove(bin, rec)
}

// storeOrRemove writes the record, or removes the file when nothing is
// pinned or held, so a released folder is left as it was.
func storeOrRemove(bin string, rec pinRecord) error {
	if len(rec.Generations) == 0 && len(rec.Holds) == 0 {
		err := os.Remove(filepath.Join(bin, pinsFile))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return writePins(bin, rec)
}

// HoldSetAside places a hold for a generation: until it is released, no
// set-aside copy of the named programs is removed, including copies made after
// the hold is placed. It is placed before the programs are replaced, so there
// is no moment at which the previous programs' copies are unprotected, and an
// interruption leaves the hold in place and everything retained. The names are
// program names without extension, as the service takes them.
func HoldSetAside(bin, generation string, programNames []string) error {
	if generation == "" || strings.ContainsAny(generation, "\x00\r\n") || len(generation) > 128 {
		return errors.New("a recovery generation needs a short plain identifier")
	}
	if len(programNames) == 0 {
		return errors.New("a hold names at least one program")
	}
	for _, name := range programNames {
		if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\:`) {
			return fmt.Errorf("%q is not a program name", name)
		}
	}
	cleanupMu.Lock()
	defer cleanupMu.Unlock()
	rec, err := readPins(bin)
	if err != nil {
		return err
	}
	merged := map[string]bool{}
	for _, name := range rec.Holds[generation] {
		merged[name] = true
	}
	for _, name := range programNames {
		merged[name] = true
	}
	list := make([]string, 0, len(merged))
	for name := range merged {
		list = append(list, name)
	}
	sort.Strings(list)
	rec.Holds[generation] = list
	return writePins(bin, rec)
}

// ReleaseHold removes a generation's hold and leaves its pins. A caller does
// this once the exact copies are pinned, so the hold's blanket protection is
// replaced by the narrower one. Releasing a generation that holds nothing is
// not an error.
func ReleaseHold(bin, generation string) error {
	cleanupMu.Lock()
	defer cleanupMu.Unlock()
	rec, err := readPins(bin)
	if err != nil {
		return err
	}
	if _, ok := rec.Holds[generation]; !ok {
		return nil
	}
	delete(rec.Holds, generation)
	return storeOrRemove(bin, rec)
}

// protection is what a recovery generation keeps: the exact copies pinned
// by file name, and the programs whose every copy is held.
type protection struct {
	copies map[string][]string
	held   map[string][]string
}

func readProtection(bin string) (protection, error) {
	rec, err := readPins(bin)
	if err != nil {
		return protection{}, err
	}
	out := protection{copies: map[string][]string{}, held: map[string][]string{}}
	for generation, names := range rec.Generations {
		for _, name := range names {
			out.copies[name] = append(out.copies[name], generation)
		}
	}
	for generation, programNames := range rec.Holds {
		for _, name := range programNames {
			out.held[name] = append(out.held[name], generation)
		}
	}
	return out, nil
}
