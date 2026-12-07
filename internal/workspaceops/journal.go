// Package workspaceops records personally confirmed workspace operations. The
// record owns every receipt, including each role's chat allocation receipt,
// which the host writes through the recorded allocation callbacks
// (docs/design/wizard-host-contract.md, Stage B as Built).
package workspaceops

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"studio/internal/resource/localfs"
	"studio/internal/statefile"
	"studio/internal/workspaces"
)

var (
	ErrStale  = &Problem{Code: "stale", Reason: "The operation revision is stale."}
	ErrBusy   = &Problem{Code: "busy", Reason: "Another operation owns this target."}
	ErrReused = &Problem{Code: "operation_reused", Reason: "The operation ID belongs to another plan."}
)

type ItemAttempt struct {
	PlanRevision int    `json:"planRevision"`
	Key          string `json:"key"`
	Precondition string `json:"precondition,omitempty"`
	State        string `json:"state"`
	Resource     string `json:"resource,omitempty"`
	Code         string `json:"code,omitempty"`
	Reason       string `json:"reason,omitempty"`
	Allocation   string `json:"allocation,omitempty"`
}

type Item struct {
	Attempts     []ItemAttempt `json:"attempts,omitempty"`
	ID           string        `json:"id"`
	Kind         string        `json:"kind"`
	Key          string        `json:"key"`
	State        string        `json:"state"`
	PlanRevision int           `json:"planRevision"`
	Precondition string        `json:"precondition,omitempty"`
	Resource     string        `json:"resource,omitempty"`
	Code         string        `json:"code,omitempty"`
	Reason       string        `json:"reason,omitempty"`
	Allocation   string        `json:"allocation,omitempty"`
	Role         *RoleReceipt  `json:"role,omitempty"`
	NotApplied   []NotApplied  `json:"notApplied,omitempty"`
}

// NotApplied is one requested model or setting that the step did not apply,
// with Dinah's own reason. A refused request is listed and never replaced.
type NotApplied struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// RoleReceipt is the role-to-chat receipt of docs/design/wizard-host-contract.md
// Table 4. The operation record owns it: Dispatched is written before the
// program is asked for a session and Chat at the first documented success
// boundary (docs/design/recorded-session-allocation.md), so a retry never
// allocates a second chat for a role.
type RoleReceipt struct {
	Dispatched bool         `json:"dispatched,omitempty"`
	NotCreated bool         `json:"notCreated,omitempty"`
	// Native is the program's own session ID, written when the program
	// answers; Chat is Dinah's chat ID, written once the chat is registered.
	Native     string       `json:"native,omitempty"`
	Chat       string       `json:"chat,omitempty"`
	BusID      string       `json:"busId,omitempty"`
	Lead       string       `json:"lead,omitempty"`
	LeadChat   string       `json:"leadChat,omitempty"`
	TeamRoom   string       `json:"teamRoom,omitempty"`
	Program    string       `json:"program,omitempty"`
	Model      string       `json:"model,omitempty"`
	NotApplied []NotApplied `json:"notApplied,omitempty"`
	Settled    string       `json:"settled,omitempty"`
}

// Unsettled reports a chat step whose outcome only the person can settle: the
// program was asked for a session and neither a session nor proof that none
// was made came back.
func (r *RoleReceipt) Unsettled() bool {
	return r != nil && r.Dispatched && r.Chat == "" && !r.NotCreated
}

func (r *RoleReceipt) clone() *RoleReceipt {
	if r == nil {
		return nil
	}
	c := *r
	c.NotApplied = append([]NotApplied(nil), r.NotApplied...)
	return &c
}

type Confirmation struct {
	Digest  string          `json:"digest"`
	Receipt string          `json:"receipt"`
	At      time.Time       `json:"at"`
	Choices json.RawMessage `json:"choices,omitempty"`
}

type TemplateReference struct {
	ID       string          `json:"id,omitempty"`
	Revision int             `json:"revision,omitempty"`
	Digest   string          `json:"digest,omitempty"`
	Origin   json.RawMessage `json:"origin,omitempty"`
}

type Record struct {
	Template     *TemplateReference `json:"template,omitempty"`
	ConfirmedBy  string             `json:"confirmedBy,omitempty"`
	Version      int                `json:"version"`
	ID           string             `json:"id"`
	Kind         string             `json:"kind"`
	Target       string             `json:"target"`
	Admission    string             `json:"admission,omitempty"`
	Workspace    string             `json:"workspace,omitempty"`
	Name         string             `json:"name,omitempty"`
	CreateFolder bool               `json:"createFolder,omitempty"`
	Rev          uint64             `json:"rev"`
	State        string             `json:"state"`
	PlanDigest   string             `json:"planDigest"`
	Plans        []Confirmation     `json:"plans"`
	Items        []Item             `json:"items"`
	Started      time.Time          `json:"started"`
	Updated      time.Time          `json:"updated"`
	Finished     *time.Time         `json:"finished,omitempty"`
}

// Journal stores one JSON record per operation. A common statefile lock orders
// target admission and record changes across windows and processes. Pending
// statefile writes are recovered before admission can inspect their targets.
type Journal struct{ Dir string }

func admission(r Record) string {
	if r.Admission != "" {
		return r.Admission
	}
	return r.Target
}

func (j Journal) locked(run func() error) error {
	return statefile.WithLock(filepath.Join(j.Dir, "journal"), run)
}

func (j Journal) path(id string) (string, error) {
	if !workspaces.ValidTemplateID(id) || localfs.NameProblem(id+".json") != "" {
		return "", errors.New("invalid operation ID")
	}
	return filepath.Join(j.Dir, id+".json"), nil
}

func (j Journal) read(id string) (Record, error) {
	var r Record
	path, err := j.path(id)
	if err != nil {
		return r, err
	}
	b, err := statefile.Read(path)
	if err != nil {
		return r, err
	}
	if json.Unmarshal(b, &r) != nil || r.ID != id || !validRecord(r) {
		return Record{}, errors.New("invalid operation record")
	}
	return r, nil
}

func (j Journal) list() ([]Record, error) {
	entries, err := os.ReadDir(j.Dir)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".pending")
		if strings.HasSuffix(name, ".json") {
			ids[strings.TrimSuffix(name, ".json")] = true
		}
	}
	ordered := make([]string, 0, len(ids))
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	out := make([]Record, 0, len(ids))
	for _, id := range ordered {
		r, err := j.read(id)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (j Journal) Read(id string) (Record, error) {
	if _, err := j.path(id); err != nil {
		return Record{}, err
	}
	if _, err := os.Lstat(j.Dir); err != nil {
		return Record{}, err
	}
	var r Record
	err := j.locked(func() error { var err error; r, err = j.read(id); return err })
	return r, err
}

func (j Journal) List(target string) ([]Record, error) {
	if _, err := os.Lstat(j.Dir); errors.Is(err, os.ErrNotExist) {
		return []Record{}, nil
	} else if err != nil {
		return nil, err
	}
	var out []Record
	err := j.locked(func() error {
		all, err := j.list()
		if err != nil {
			return err
		}
		out = []Record{}
		for _, r := range all {
			if target == "" || r.Target == target || admission(r) == target {
				out = append(out, r)
			}
		}
		return nil
	})
	return out, err
}

func (j Journal) write(r Record) error {
	if !validRecord(r) {
		return errors.New("invalid operation record")
	}
	path, err := j.path(r.ID)
	if err != nil {
		return err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return statefile.Write(path, b)
}

func (j Journal) Begin(r Record) (Record, error) {
	var out Record
	err := j.locked(func() error {
		if _, err := j.path(r.ID); err != nil {
			return err
		}
		if r.Target == "" || r.PlanDigest == "" || (r.Kind != "create" && r.Kind != "update" && r.Kind != "team") {
			return errors.New("invalid operation intent")
		}
		previous, err := j.read(r.ID)
		if err == nil {
			if previous.PlanDigest != r.PlanDigest || previous.Target != r.Target || previous.Kind != r.Kind {
				return ErrReused
			}
			out = previous
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		all, err := j.list()
		if err != nil {
			return err
		}
		for _, other := range all {
			if admission(other) == admission(r) && other.State != "finished" && other.State != "stopped" {
				return ErrBusy
			}
		}
		r.Version = 1
		r.Rev = 1
		r.State = "running"
		r.Started = time.Now().UTC()
		r.Updated = r.Started
		if err := j.write(r); err != nil {
			return err
		}
		out = r
		return nil
	})
	return out, err
}

// Change persists a transition before the caller may act on it. A failed
// callback writes nothing. Identity fields cannot change through a transition.
func (j Journal) Change(id string, rev uint64, change func(*Record) error) (Record, error) {
	var out Record
	err := j.locked(func() error {
		r, err := j.read(id)
		if err != nil {
			return err
		}
		if r.Rev != rev {
			return ErrStale
		}
		identity, kind, target, started := r.ID, r.Kind, r.Target, r.Started
		if err := change(&r); err != nil {
			return err
		}
		if r.ID != identity || r.Kind != kind || r.Target != target || r.Started != started || r.Rev != rev {
			return errors.New("operation identity cannot change")
		}
		if r.State != "stopped" && r.State != "finished" {
			all, err := j.list()
			if err != nil {
				return err
			}
			for _, other := range all {
				if other.ID != id && admission(other) == admission(r) && other.State != "stopped" && other.State != "finished" {
					return ErrBusy
				}
			}
		}
		r.Rev++
		r.Updated = time.Now().UTC()
		if r.State == "finished" {
			r.Finished = &r.Updated
		}
		if err := j.write(r); err != nil {
			return err
		}
		out = r
		return nil
	})
	return out, err
}

func validRecord(r Record) bool {
	if r.Version != 1 || !workspaces.ValidTemplateID(r.ID) || r.Rev == 0 || r.Target == "" || (r.Kind != "create" && r.Kind != "update" && r.Kind != "team") {
		return false
	}
	switch r.State {
	case "running", "stopping", "stopped", "needs-attention", "finished":
	default:
		return false
	}
	seen := map[string]bool{}
	for _, item := range r.Items {
		if item.ID == "" || seen[item.ID] {
			return false
		}
		seen[item.ID] = true
		switch item.Kind {
		case "workspace", "source", "directory", "file", "role", "group", "budget", "template", "brief":
		default:
			return false
		}
		switch item.State {
		case "pending", "running", "succeeded", "failed", "unknown", "declined", "skipped":
		default:
			return false
		}
		if r.State == "finished" && item.State != "succeeded" && item.State != "declined" && item.State != "skipped" {
			return false
		}
	}
	return true
}
