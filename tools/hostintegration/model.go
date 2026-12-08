// Package hostintegration observes, and rolls back, what an installation
// writes outside the program folder: the user's PATH, the registrations that
// make a program known to the system, and the shortcuts and desktop entries
// that start it.
//
// It does not trust a description of what the installer writes. A caller takes
// a snapshot of each scope before the installation and another after it, and
// the difference between them is the installer's actual writes. The rollback
// inverts that difference and nothing else, so an entry the installation did
// not touch is never touched, and an entry the person changed after the
// installation is left as the person left it.
package hostintegration

import (
	"errors"
	"fmt"
	"sort"
)

// Kind says what an entry is.
type Kind string

const (
	// KindValue is a registry value.
	KindValue Kind = "value"
	// KindKey is a registry key, recorded so that a key an installation created
	// can be removed once its values are gone.
	KindKey Kind = "key"
	// KindFile is a file in a watched folder, with its content.
	KindFile Kind = "file"
)

// ID identifies an entry within a snapshot.
type ID struct {
	Scope string `json:"scope"`
	Kind  Kind   `json:"kind"`
	Path  string `json:"path"`
	Name  string `json:"name,omitempty"`
}

func (i ID) String() string { return fmt.Sprintf("%s|%s|%s|%s", i.Scope, i.Kind, i.Path, i.Name) }

// Entry is one observed item. Type and Data are meaningful for a value (the
// registry's value type and its raw bytes) and Data alone for a file (its
// content). A key has neither.
type Entry struct {
	ID   ID     `json:"id"`
	Type uint32 `json:"type,omitempty"`
	Data []byte `json:"data,omitempty"`
}

func (e Entry) same(o Entry) bool {
	return e.ID == o.ID && e.Type == o.Type && string(e.Data) == string(o.Data)
}

// Snapshot is every entry observed in the watched scopes, by identity.
type Snapshot map[ID]Entry

// Op is what the installation did to an entry.
type Op string

const (
	OpAdd    Op = "add"
	OpModify Op = "modify"
	OpRemove Op = "remove"
)

// Change is one observed difference between two snapshots.
type Change struct {
	ID     ID     `json:"id"`
	Op     Op     `json:"op"`
	Before *Entry `json:"before,omitempty"`
	After  *Entry `json:"after,omitempty"`
}

// Diff lists what changed between before and after, in a stable order.
func Diff(before, after Snapshot) []Change {
	var out []Change
	for id, b := range before {
		a, ok := after[id]
		bb := b
		switch {
		case !ok:
			out = append(out, Change{ID: id, Op: OpRemove, Before: &bb})
		case !a.same(b):
			aa := a
			out = append(out, Change{ID: id, Op: OpModify, Before: &bb, After: &aa})
		}
	}
	for id, a := range after {
		if _, ok := before[id]; !ok {
			aa := a
			out = append(out, Change{ID: id, Op: OpAdd, After: &aa})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID.String() < out[j].ID.String() })
	return out
}

// ErrNotEmpty is returned when a key still holds entries and is therefore not
// removed. The rollback treats it as the key belonging, in part, to somebody
// else.
var ErrNotEmpty = errors.New("the key still holds other entries")

// Applier reads and writes the system the entries live in.
type Applier interface {
	// Get returns the current entry for id, and whether it exists.
	Get(id ID) (Entry, bool, error)
	// Put creates or overwrites the entry, creating any parent it needs.
	Put(e Entry) error
	// Delete removes a value or a file. It removes a key only when nothing is
	// left in it and returns ErrNotEmpty otherwise.
	Delete(id ID) error
}

// Outcome is what a rollback did about one change.
type Outcome string

const (
	// Restored means the entry now has the value it had before.
	Restored Outcome = "restored"
	// Removed means an entry the installation added is gone.
	Removed Outcome = "removed"
	// AlreadyRestored means nothing needed doing, as after an interrupted
	// rollback is run again.
	AlreadyRestored Outcome = "already restored"
	// PreservedChangedSince means the entry no longer has the value the
	// installation gave it, so somebody changed it afterwards and it was left.
	PreservedChangedSince Outcome = "preserved: changed since the installation"
	// PreservedShared means a key the installation created also holds entries
	// it did not write, so the key was left.
	PreservedShared Outcome = "preserved: the key holds other entries"
)

// Action is the record of one change and what the rollback did.
type Action struct {
	ID      ID      `json:"id"`
	Op      Op      `json:"op"`
	Outcome Outcome `json:"outcome"`
}

// Rollback inverts the changes in reverse order and reports what it did. Each
// step is conditional on what is there now and each step converges, so a
// rollback that stops partway, for any reason, can be run again and finishes
// without undoing anything it already did. The after hook, if set, is called
// after every step and may return an error to stop the rollback there, which
// is how an interruption is rehearsed.
func Rollback(changes []Change, host Applier, after func(step int) error) ([]Action, error) {
	var done []Action
	// Values and files go before the keys that contain them, and a created key
	// goes last, so a key is only removed once its own values have gone.
	order := append([]Change(nil), changes...)
	rank := func(c Change) int {
		if c.ID.Kind == KindKey && c.Op == OpAdd {
			return 2
		}
		return 1
	}
	sort.SliceStable(order, func(i, j int) bool {
		if ri, rj := rank(order[i]), rank(order[j]); ri != rj {
			return ri < rj
		}
		// Deepest path first: a path sorts after its own prefix, so a child key
		// comes before its parent. Comparing the whole identifier would not do,
		// since its field separator sorts after a path separator.
		if order[i].ID.Path != order[j].ID.Path {
			return order[i].ID.Path > order[j].ID.Path
		}
		return order[i].ID.String() > order[j].ID.String()
	})
	for step, c := range order {
		act, err := invert(c, host)
		if err != nil {
			return done, fmt.Errorf("rolling back %s: %w", c.ID, err)
		}
		done = append(done, act)
		if after != nil {
			if err := after(step + 1); err != nil {
				return done, err
			}
		}
	}
	return done, nil
}

func invert(c Change, host Applier) (Action, error) {
	act := Action{ID: c.ID, Op: c.Op}
	cur, exists, err := host.Get(c.ID)
	if err != nil {
		return act, err
	}
	switch c.Op {
	case OpAdd:
		switch {
		case !exists:
			act.Outcome = AlreadyRestored
		case c.ID.Kind != KindKey && !cur.same(*c.After):
			act.Outcome = PreservedChangedSince
		default:
			if err := host.Delete(c.ID); err != nil {
				if errors.Is(err, ErrNotEmpty) {
					act.Outcome = PreservedShared
					return act, nil
				}
				return act, err
			}
			act.Outcome = Removed
		}
	case OpModify:
		switch {
		case exists && cur.same(*c.Before):
			act.Outcome = AlreadyRestored
		case !exists || !cur.same(*c.After):
			act.Outcome = PreservedChangedSince
		default:
			if err := host.Put(*c.Before); err != nil {
				return act, err
			}
			act.Outcome = Restored
		}
	case OpRemove:
		if exists {
			if cur.same(*c.Before) {
				act.Outcome = AlreadyRestored
			} else {
				act.Outcome = PreservedChangedSince
			}
			return act, nil
		}
		if err := host.Put(*c.Before); err != nil {
			return act, err
		}
		act.Outcome = Restored
	}
	return act, nil
}
