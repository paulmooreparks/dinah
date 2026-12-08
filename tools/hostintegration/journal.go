package hostintegration

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// A snapshot difference attributes every change between two snapshots to the
// installer, and that is wrong whenever something else writes while the
// installer runs. A person who edits a shortcut during the installation, or
// another program that registers itself, makes a change the installer did not
// make, and inverting the difference would undo it. The journal is the
// authority for inversion instead. The installer's own operations are
// recorded, each with the state of its target just before it, and the rollback
// inverts those operations and no others. Snapshot differences remain useful
// as observations, to see what an installer did and to check that its journal
// is complete, and the Diff and Rollback functions in this package serve that
// purpose.
//
// The journal is written ahead. An operation's intent, with the prior state
// of its target, is written and synced before the operation is applied, and a
// completion marker is written after. A process that stops anywhere, even
// between the write and the marker, leaves a journal from which the rollback
// can tell what happened without a final scan of the machine.

// Record is one line of a journal.
type Record struct {
	Seq      int    `json:"seq"`
	State    string `json:"state"` // "intended" or "done"
	Op       string `json:"op"`    // "put" or "delete"; empty on a "done" record
	ID       ID     `json:"id"`
	Before   *Entry `json:"before,omitempty"`   // the target just before the operation, nil if absent
	Intended *Entry `json:"intended,omitempty"` // the entry a put writes
}

// Recorder is an Applier that journals every change before it makes it. An
// installer performs its host writes through a Recorder, and the journal it
// leaves is what a rollback inverts.
type Recorder struct {
	host Applier
	f    *os.File
	seq  int

	// Hooks for rehearsing a process that stops partway. They are set by tests
	// only and are never set in production.
	afterIntent func(seq int)
	afterApply  func(seq int)
}

// NewRecorder opens a journal at path, creating it if it does not exist, and
// returns a Recorder that applies changes to host. An existing journal is
// continued, so an installation that resumes after an interruption keeps one
// journal.
func NewRecorder(host Applier, path string) (*Recorder, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	recs, err := readJournal(path)
	if err != nil {
		f.Close()
		return nil, err
	}
	r := &Recorder{host: host, f: f}
	for _, rec := range recs {
		if rec.Seq > r.seq {
			r.seq = rec.Seq
		}
	}
	return r, nil
}

// Close closes the journal.
func (r *Recorder) Close() error { return r.f.Close() }

func (r *Recorder) append(rec Record) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if _, err := r.f.Write(append(data, '\n')); err != nil {
		return err
	}
	return r.f.Sync()
}

// Get implements Applier by reading the host.
func (r *Recorder) Get(id ID) (Entry, bool, error) { return r.host.Get(id) }

// Put journals the intent with the prior state of the target, applies the
// write, and journals its completion. A registry value whose ancestor keys do
// not exist gets those keys journaled and created first, so a rollback can
// remove the keys the installation made and only those.
func (r *Recorder) Put(e Entry) error {
	if e.ID.Kind == KindValue {
		if err := r.ensureKeys(e.ID); err != nil {
			return err
		}
	}
	return r.do("put", e.ID, &e)
}

// Delete journals the intent with the prior state of the target, applies the
// delete, and journals its completion.
func (r *Recorder) Delete(id ID) error { return r.do("delete", id, nil) }

func (r *Recorder) ensureKeys(id ID) error {
	if id.Path == "" {
		return nil
	}
	parts := strings.Split(id.Path, `\`)
	for i := range parts {
		path := strings.Join(parts[:i+1], `\`)
		kid := ID{Scope: id.Scope, Kind: KindKey, Path: path}
		if _, exists, err := r.host.Get(kid); err != nil {
			return err
		} else if exists {
			continue
		}
		if err := r.do("put", kid, &Entry{ID: kid}); err != nil {
			return err
		}
	}
	return nil
}

func (r *Recorder) do(op string, id ID, intended *Entry) error {
	before, existed, err := r.host.Get(id)
	if err != nil {
		return err
	}
	r.seq++
	seq := r.seq
	rec := Record{Seq: seq, State: "intended", Op: op, ID: id, Intended: intended}
	if existed {
		b := before
		rec.Before = &b
	}
	if err := r.append(rec); err != nil {
		return err
	}
	if r.afterIntent != nil {
		r.afterIntent(seq)
	}
	if op == "put" {
		err = r.host.Put(*intended)
	} else {
		err = r.host.Delete(id)
	}
	if r.afterApply != nil {
		r.afterApply(seq)
	}
	if err != nil {
		return err
	}
	return r.append(Record{Seq: seq, State: "done", ID: id})
}

// readJournal reads every complete record. A last line that is cut off is a
// record whose write was interrupted before its sync, which is before the
// operation it announced was applied, so it is ignored.
func readJournal(path string) ([]Record, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	var lines [][]byte
	for sc.Scan() {
		lines = append(lines, append([]byte(nil), sc.Bytes()...))
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	for i, line := range lines {
		if len(line) == 0 {
			continue
		}
		var rec Record
		if err := json.Unmarshal(line, &rec); err != nil {
			if i == len(lines)-1 {
				break
			}
			return nil, fmt.Errorf("the journal is damaged at line %d: %w", i+1, err)
		}
		out = append(out, rec)
	}
	return out, nil
}

// RollbackJournal inverts the operations in the journal at path, newest first,
// and only those. For each operation it compares what is there now with what
// the operation wrote and with what was there before it:
//
//   - If the target still holds what the operation wrote, the operation is
//     inverted: the prior value is put back, or what the operation added is
//     removed.
//   - If the target already holds what was there before, nothing is done. This
//     is the state of an operation that was journaled and never applied, and of
//     one whose inversion already ran.
//   - If the target holds anything else, somebody else changed it, and it is
//     left as it is.
//
// Because the comparison is made at rollback time against the journaled
// values, an interruption at any point, of the installation or of this
// rollback, leaves a state this function finishes when it is run again. The
// after hook is called after each operation and may return an error to stop
// the rollback there.
func RollbackJournal(path string, host Applier, after func(step int) error) ([]Action, error) {
	recs, err := readJournal(path)
	if err != nil {
		return nil, err
	}
	ops := map[int]Record{}
	var order []int
	for _, rec := range recs {
		if rec.State != "intended" {
			continue
		}
		if _, dup := ops[rec.Seq]; !dup {
			order = append(order, rec.Seq)
		}
		ops[rec.Seq] = rec
	}
	var done []Action
	for step := len(order) - 1; step >= 0; step-- {
		rec := ops[order[step]]
		act, err := invertRecord(rec, host)
		if err != nil {
			return done, fmt.Errorf("rolling back %s: %w", rec.ID, err)
		}
		done = append(done, act)
		if after != nil {
			if err := after(len(done)); err != nil {
				return done, err
			}
		}
	}
	return done, nil
}

func invertRecord(rec Record, host Applier) (Action, error) {
	act := Action{ID: rec.ID, Op: Op(rec.Op)}
	cur, exists, err := host.Get(rec.ID)
	if err != nil {
		return act, err
	}
	isKey := rec.ID.Kind == KindKey
	matchesBefore := (rec.Before == nil && !exists) || (rec.Before != nil && exists && (isKey || cur.same(*rec.Before)))
	var matchesWritten bool
	if rec.Op == "put" {
		matchesWritten = exists && (isKey || cur.same(*rec.Intended))
	} else {
		matchesWritten = !exists
	}
	switch {
	case matchesBefore:
		// The operation was never applied, or this inversion already ran.
		act.Outcome = AlreadyRestored
	case !matchesWritten:
		act.Outcome = PreservedChangedSince
	case rec.Before == nil:
		// The operation added the target.
		if err := host.Delete(rec.ID); err != nil {
			if errors.Is(err, ErrNotEmpty) {
				act.Outcome = PreservedShared
				return act, nil
			}
			return act, err
		}
		act.Outcome = Removed
	default:
		// The operation replaced or deleted a target that existed.
		if err := host.Put(*rec.Before); err != nil {
			return act, err
		}
		act.Outcome = Restored
	}
	return act, nil
}
