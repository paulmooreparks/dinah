package workspaceops

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestJournalRecoversPendingIntentBeforeAdmittingAnotherTarget(t *testing.T) {
	dir := t.TempDir()
	r := Record{Version: 1, ID: "interrupted", Kind: "create", Target: "folder", PlanDigest: "digest", Rev: 1, State: "running"}
	next, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := json.Marshal(struct {
		Version  int
		Previous []byte
		Next     []byte
	}{Version: 1, Next: next})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "interrupted.json.pending"), pending, 0600); err != nil {
		t.Fatal(err)
	}
	j := Journal{Dir: dir}
	if _, err = j.Begin(Record{ID: "another", Kind: "create", Target: "folder", PlanDigest: "new"}); !errors.Is(err, ErrBusy) {
		t.Fatalf("pending intent ignored: %v", err)
	}
	loaded, err := j.Read("interrupted")
	if err != nil || loaded.State != "running" {
		t.Fatalf("pending recovery: %+v %v", loaded, err)
	}
}

func TestJournalKeepsIntentAcrossRestartAndRefusesStaleReceipt(t *testing.T) {
	dir := t.TempDir()
	j := Journal{Dir: dir}
	r, err := j.Begin(Record{ID: "op-one", Kind: "create", Target: "folder-one", PlanDigest: "digest", Items: []Item{{ID: "file-one", Kind: "file", State: "pending"}}})
	if err != nil {
		t.Fatal(err)
	}
	r, err = j.Change(r.ID, r.Rev, func(r *Record) error { r.Items[0].State = "running"; return nil })
	if err != nil {
		t.Fatal(err)
	}
	other := Journal{Dir: dir}
	loaded, err := other.Read(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Items[0].State != "running" || loaded.Rev != r.Rev {
		t.Fatalf("intent lost: %+v", loaded)
	}
	if _, err = other.Change(r.ID, r.Rev-1, func(r *Record) error { r.Items[0].State = "succeeded"; return nil }); !errors.Is(err, ErrStale) {
		t.Fatalf("stale receipt accepted: %v", err)
	}
	loaded, err = other.Change(r.ID, r.Rev, func(r *Record) error { r.Items[0].State = "succeeded"; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Items[0].State != "succeeded" {
		t.Fatal("receipt not saved")
	}
}

func TestJournalAdmitsOnlyOneOperationPerTarget(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, id := range []string{"one", "two"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_, err := (Journal{Dir: dir}).Begin(Record{ID: id, Kind: "create", Target: "same-folder", PlanDigest: "digest"})
			results <- err
		}(id)
	}
	wg.Wait()
	close(results)
	successes, busy := 0, 0
	for err := range results {
		if err == nil {
			successes++
		} else if errors.Is(err, ErrBusy) {
			busy++
		} else {
			t.Fatal(err)
		}
	}
	if successes != 1 || busy != 1 {
		t.Fatalf("admission: %d successful, %d busy", successes, busy)
	}
}

func TestJournalNeverReplacesCorruptStateOrReusesAnID(t *testing.T) {
	dir := t.TempDir()
	j := Journal{Dir: dir}
	r, err := j.Begin(Record{ID: "one", Kind: "create", Target: "target", PlanDigest: "first"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = j.Begin(Record{ID: "one", Kind: "create", Target: "target", PlanDigest: "second"}); !errors.Is(err, ErrReused) {
		t.Fatalf("reused: %v", err)
	}
	if again, err := j.Begin(Record{ID: "one", Kind: "create", Target: "target", PlanDigest: "first"}); err != nil || again.Rev != r.Rev {
		t.Fatalf("idempotent begin: %+v %v", again, err)
	}
	path := filepath.Join(dir, "one.json")
	if err = os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = j.Change("one", r.Rev, func(r *Record) error { return nil }); err == nil {
		t.Fatal("corrupt record overwritten")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "broken" {
		t.Fatal("corrupt evidence changed")
	}
}

func TestJournalResumeCannotTakeAnOccupiedTarget(t *testing.T) {
	j := Journal{Dir: t.TempDir()}
	r, err := j.Begin(Record{ID: "first", Kind: "create", Target: "same", PlanDigest: "one"})
	if err != nil {
		t.Fatal(err)
	}
	r, err = j.Change(r.ID, r.Rev, func(r *Record) error { r.State = "stopped"; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err = j.Begin(Record{ID: "second", Kind: "create", Target: "same", PlanDigest: "two"}); err != nil {
		t.Fatal(err)
	}
	if _, err = j.Change(r.ID, r.Rev, func(r *Record) error { r.State = "running"; return nil }); !errors.Is(err, ErrBusy) {
		t.Fatalf("resume took occupied target: %v", err)
	}
}

func TestJournalCreationAndUpdateShareOneAdmissionIdentity(t *testing.T) {
	j := Journal{Dir: t.TempDir()}
	if _, err := j.Begin(Record{ID: "create", Kind: "create", Target: "folder-path", Admission: "same-folder", PlanDigest: "one"}); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Begin(Record{ID: "update", Kind: "update", Target: "workspace-id", Admission: "same-folder", PlanDigest: "two"}); !errors.Is(err, ErrBusy) {
		t.Fatalf("an update ran beside creation of its workspace: %v", err)
	}
}

func TestJournalRefusesAnUnrecognisedItemStateWithoutReplacingTheRecord(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"version":1,"id":"bad-state","kind":"create","target":"folder","rev":1,"state":"running","items":[{"id":"file","kind":"file","state":"unexpected"}]}`)
	file := filepath.Join(dir, "bad-state.json")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	j := Journal{Dir: dir}
	if _, err := j.Read("bad-state"); err == nil {
		t.Fatal("unrecognised item state accepted")
	}
	if _, err := j.Begin(Record{ID: "another", Kind: "create", Target: "folder", PlanDigest: "digest"}); err == nil {
		t.Fatal("corrupt admission record ignored")
	}
	after, _ := os.ReadFile(file)
	if string(after) != string(data) {
		t.Fatal("corrupt record was replaced")
	}
}

func TestJournalRejectsReservedDeviceFileNames(t *testing.T) {
	j := Journal{Dir: filepath.Join(t.TempDir(), "operations")}
	for _, id := range []string{"CON", "NUL", "LPT1", "COM9"} {
		if _, err := j.path(id); err == nil {
			t.Errorf("accepted reserved file name %q", id)
		}
	}
	if _, err := os.Stat(j.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("path validation wrote state")
	}
}

func TestJournalListsWorkspaceOperationsByFolder(t *testing.T) {
	j := Journal{Dir: t.TempDir()}
	if _, err := j.Begin(Record{ID: "update", Kind: "update", Target: "workspace-id", Admission: "folder-path", PlanDigest: "example"}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"folder-path", "workspace-id"} {
		records, err := j.List(target)
		if err != nil || len(records) != 1 || records[0].ID != "update" {
			t.Fatalf("list %q: %+v %v", target, records, err)
		}
	}
}
