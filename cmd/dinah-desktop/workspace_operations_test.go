package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

func init() {
	workspaces.RegisterSourceKind("operation-sample", workspaces.SourceKind{Read: func(x workspaces.ExportSource) (workspaces.ExportSource, error) {
		var key string
		if json.Unmarshal(x.Extra["key"], &key) != nil || key == "" {
			return x, errors.New("source key is required")
		}
		return x, nil
	}})
}

func operationPackage(t *testing.T, revision int, text string) []byte {
	t.Helper()
	sum := sha256.Sum256([]byte(text))
	doc := map[string]any{"format": "dinah-workspace-template", "version": 1, "id": "example.setup", "revision": revision, "title": "Example Workspace", "sources": []any{map[string]any{"id": "handbook", "kind": "operation-sample", "name": "Handbook", "locator": map[string]any{"key": "example"}}}, "folder": map[string]any{"files": []any{map[string]any{"id": "notes", "path": "notes/readme.txt", "sha256": hex.EncodeToString(sum[:]), "size": len(text), "text": text}}}}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWorkspaceOperationCreatesOnlyAfterPageConfirmation(t *testing.T) {
	a := onComputer(t, t.TempDir())
	root := filepath.Join(t.TempDir(), "created")
	review, err := a.PlanWorkspaceOperation(WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "create", Target: root, CreateFolder: true, Name: "Chosen Name", Origin: json.RawMessage(`{"reference":"example"}`)}, Package: operationPackage(t, 1, "first")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.operationService().Begin(context.Background(), "example-operation", review.Plan.Digest, review.Actions[0].Token); !errors.Is(err, workspaceops.ErrNotAuthorized) {
		t.Fatalf("non-page authority: %v", err)
	}
	if _, err = os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("planning or an unauthorised call created the folder")
	}
	view, err := a.BeginWorkspaceOperation("example-operation", review.Plan.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	if view.Record.State != "finished" || view.Summary.NotDone != 0 {
		t.Fatalf("operation: %+v", view)
	}
	record, err := a.workspaceSourceRecord(view.Record.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	if record.Name != "Chosen Name" || record.CreatedBy != "example-operation" || len(record.Sources) != 2 || record.Template == nil || record.Template.ID != "example.setup" {
		t.Fatalf("registry receipt: %+v", record)
	}
	if string(record.Template.Origin) != `{"reference":"example"}` {
		t.Fatal("opaque origin not preserved")
	}
	b, err := os.ReadFile(filepath.Join(root, "notes", "readme.txt"))
	if err != nil || string(b) != "first" {
		t.Fatalf("stock file: %q %v", b, err)
	}
	if record.Template.Items["handbook"].Operation != "example-operation" {
		t.Fatal("source attachment has no atomic ownership receipt")
	}
	again, err := a.BeginWorkspaceOperation("example-operation", review.Plan.Digest, "expired-review")
	if err != nil || again.Record.Rev != view.Record.Rev {
		t.Fatalf("repeat Begin: %+v %v", again, err)
	}
}

func TestWorkspaceOperationUpdateKeepsALocalEdit(t *testing.T) {
	a := onComputer(t, t.TempDir())
	root := filepath.Join(t.TempDir(), "created")
	review, err := a.PlanWorkspaceOperation(WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "create", Target: root, CreateFolder: true}, Package: operationPackage(t, 1, "first")})
	if err != nil {
		t.Fatal(err)
	}
	created, err := a.BeginWorkspaceOperation("create-example", review.Plan.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "notes", "readme.txt"), []byte("person's edit"), 0600); err != nil {
		t.Fatal(err)
	}
	req := WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "update", Target: created.Record.Workspace, Choices: map[string]workspaceops.Choice{"notes": {Conflict: "replace"}}}, Package: operationPackage(t, 2, "second")}
	unsafe, err := a.PlanWorkspaceOperation(req)
	if err != nil {
		t.Fatal(err)
	}
	blocked := false
	for _, item := range unsafe.Plan.Items {
		if item.ID == "notes" {
			blocked = item.Code == "conflict" && item.Classification == "edited-locally"
		}
	}
	if !blocked {
		t.Fatal("update offered replacement of a local edit")
	}
	req.Choices["notes"] = workspaceops.Choice{Conflict: "keep"}
	keep, err := a.PlanWorkspaceOperation(req)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := a.BeginWorkspaceOperation("update-example", keep.Plan.Digest, keep.Actions[0].Token)
	if err != nil || updated.Record.State != "finished" {
		t.Fatalf("keep update: %+v %v", updated, err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "notes", "readme.txt"))
	if string(b) != "person's edit" {
		t.Fatal("local edit changed")
	}
	record, err := a.workspaceSourceRecord(created.Record.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	if len(record.Sources) != 2 || record.Template.Revision != 2 {
		t.Fatalf("update duplicated a source or lost metadata: %+v", record)
	}
}

func TestWorkspaceOperationResumesAfterRegistryEffectBeforeReceipt(t *testing.T) {
	for _, boundary := range []string{"workspace", "source"} {
		t.Run(boundary, func(t *testing.T) {
			a := onComputer(t, t.TempDir())
			root := filepath.Join(t.TempDir(), "created")
			id := "interrupted-" + boundary
			req := WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "create", Target: root, CreateFolder: true}, Package: operationPackage(t, 1, "first")}
			review, err := a.PlanWorkspaceOperation(req)
			if err != nil {
				t.Fatal(err)
			}
			original := saveRegistry
			crash := errors.New("simulated interruption after durable registry effect")
			t.Cleanup(func() { saveRegistry = original })
			saveRegistry = func(dir string, records []WorkspaceRecord) error {
				if err := original(dir, records); err != nil {
					return err
				}
				for _, record := range records {
					if record.CreatedBy == id {
						if boundary == "workspace" || record.Template != nil && record.Template.Items["handbook"].Operation == id {
							panic(crash)
						}
					}
				}
				return nil
			}
			var got any
			func() {
				defer func() { got = recover() }()
				_, _ = a.BeginWorkspaceOperation(id, review.Plan.Digest, review.Actions[0].Token)
			}()
			saveRegistry = original
			if got != crash {
				t.Fatalf("expected registry boundary interruption, got %v", got)
			}
			before, err := workspaces.Load(configDir())
			if err != nil {
				t.Fatal(err)
			}
			index := workspaces.IndexAt(before, review.Plan.Environment.Root)
			if index < 0 {
				t.Fatal("durable workspace effect is absent")
			}
			workspaceID := before[index].ID
			restarted := closeBusWhenDone(t, NewApp())
			if restarted.startupErr != nil {
				t.Fatal(restarted.startupErr)
			}
			req.Operation = id
			remaining, err := restarted.PlanWorkspaceOperation(req)
			if err != nil {
				t.Fatal(err)
			}
			finished, err := restarted.ResumeWorkspaceOperation(id, remaining.Plan.Digest, remaining.Actions[0].Token)
			if err != nil || finished.Record.State != "finished" {
				t.Fatalf("restart resume: %+v %v", finished, err)
			}
			if finished.Record.Workspace != workspaceID {
				t.Fatal("resume replaced the workspace identity")
			}
			record, err := restarted.workspaceSourceRecord(workspaceID)
			if err != nil {
				t.Fatal(err)
			}
			if len(record.Sources) != 2 {
				t.Fatalf("source repeated or lost: %+v", record.Sources)
			}
			if boundary == "source" && record.Template.Items["handbook"].Resource != before[index].Template.Items["handbook"].Resource {
				t.Fatal("resume allocated another source")
			}
			b, err := os.ReadFile(filepath.Join(root, "notes", "readme.txt"))
			if err != nil || string(b) != "first" {
				t.Fatalf("resumed stock bytes: %q %v", b, err)
			}
		})
	}
}

func TestWorkspaceOperationUpdatesOwnedSourceWithoutReplacingLocalEdits(t *testing.T) {
	a := onComputer(t, t.TempDir())
	root := filepath.Join(t.TempDir(), "created")
	first := operationPackage(t, 1, "first")
	review, err := a.PlanWorkspaceOperation(WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "create", Target: root, CreateFolder: true}, Package: first})
	if err != nil {
		t.Fatal(err)
	}
	made, err := a.BeginWorkspaceOperation("source-create", review.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	record, _ := a.workspaceSourceRecord(made.Workspace)
	originalID := record.Template.Items["handbook"].Resource
	var document map[string]any
	if err := json.Unmarshal(operationPackage(t, 2, "first"), &document); err != nil {
		t.Fatal(err)
	}
	document["sources"].([]any)[0].(map[string]any)["locator"] = map[string]any{"key": "revised"}
	next, _ := json.Marshal(document)
	req := WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "update", Target: made.Workspace}, Package: next}
	keep, err := a.PlanWorkspaceOperation(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range keep.Items {
		if item.ID == "handbook" && (item.Action != "keep" || item.Classification != "changed") {
			t.Fatalf("changed source default: %+v", item)
		}
	}
	yes := true
	req.Choices = map[string]workspaceops.Choice{"handbook": {Include: &yes}}
	change, err := a.PlanWorkspaceOperation(req)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := a.BeginWorkspaceOperation("source-update", change.Digest, change.Actions[0].Token)
	if err != nil || updated.State != "finished" {
		t.Fatalf("source update: %+v %v", updated, err)
	}
	record, _ = a.workspaceSourceRecord(made.Workspace)
	if len(record.Sources) != 2 || record.Template.Items["handbook"].Resource != originalID {
		t.Fatalf("source replaced or duplicated: %+v", record)
	}
	for _, source := range record.Sources {
		if source.ID == originalID && string(source.Extra["key"]) != `"revised"` {
			t.Fatalf("source did not update: %+v", source)
		}
	}
	if err := a.updateSettings(func(s *Settings) error {
		at := workspaces.Index(s.WorkspaceRecords, made.Workspace)
		for i := range s.WorkspaceRecords[at].Sources {
			source := &s.WorkspaceRecords[at].Sources[i]
			if source.ID == originalID {
				source.Extra["key"] = json.RawMessage(`"local"`)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	document["revision"] = 3
	next, _ = json.Marshal(document)
	req.Package = next
	req.Choices = nil
	local, err := a.PlanWorkspaceOperation(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range local.Items {
		if item.ID == "handbook" && (item.Action != "keep" || item.Classification != "kept-local") {
			t.Fatalf("local source edit: %+v", item)
		}
	}
}

func TestWorkspaceOperationListsRemovedItemsAndChecksItsTemplateBase(t *testing.T) {
	a := onComputer(t, t.TempDir())
	root := filepath.Join(t.TempDir(), "created")
	review, err := a.PlanWorkspaceOperation(WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "create", Target: root, CreateFolder: true}, Package: operationPackage(t, 1, "first")})
	if err != nil {
		t.Fatal(err)
	}
	made, err := a.BeginWorkspaceOperation("removal-create", review.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err = json.Unmarshal(operationPackage(t, 2, "first"), &document); err != nil {
		t.Fatal(err)
	}
	delete(document, "folder")
	delete(document, "sources")
	next, _ := json.Marshal(document)
	req := WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "update", Target: made.Workspace}, Package: next}
	update, err := a.PlanWorkspaceOperation(req)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, item := range update.Items {
		if item.Classification == "suggested-removal" {
			count++
			if item.Action != "keep" {
				t.Fatalf("removal is destructive: %+v", item)
			}
		}
	}
	if count != 2 {
		t.Fatalf("removal count=%d, items=%+v", count, update.Items)
	}
	record, _ := a.workspaceSourceRecord(made.Workspace)
	cache := filepath.Join(configDir(), "templates", record.Template.Digest+".json")
	if err = os.WriteFile(cache, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.PlanWorkspaceOperation(req); err == nil {
		t.Fatal("corrupt applied metadata was trusted")
	}
}
