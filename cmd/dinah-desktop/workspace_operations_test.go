package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	encoded, _ := json.Marshal(record.Template)
	var metadata map[string]any
	_ = json.Unmarshal(encoded, &metadata)
	if metadata["appliedAt"] == nil || metadata["items"].(map[string]any)["handbook"].(map[string]any)["state"] != "applied" {
		t.Fatalf("applied metadata lacks state or time: %s", encoded)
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
	if len(record.Sources) != 2 || record.Template.Items["handbook"].Resource == originalID {
		t.Fatalf("changed locator reused the old mount identity or duplicated a source: %+v", record)
	}
	updatedID := record.Template.Items["handbook"].Resource
	oldRef := ResourceRef{WorkspaceID: made.Workspace, SourceID: originalID, Path: "."}
	if _, err := (workspaceVFS{service: a.resourceService()}).resourceSource(oldRef); err == nil {
		t.Fatal("old resource ID still resolves after locator replacement")
	}
	newRef := ResourceRef{WorkspaceID: made.Workspace, SourceID: updatedID, Path: "."}
	if _, err := (workspaceVFS{service: a.resourceService(), expected: &oldRef}).resourceSource(newRef); err == nil {
		t.Fatal("old expected mount permits the replacement identity")
	}
	for _, source := range record.Sources {
		if source.ID == originalID {
			t.Fatal("old resource identity still routes after locator replacement")
		}
	}
	for _, source := range record.Sources {
		if source.ID == updatedID && string(source.Extra["key"]) != `"revised"` {
			t.Fatalf("source did not update: %+v", source)
		}
	}
	if err := a.updateSettings(func(s *Settings) error {
		at := workspaces.Index(s.WorkspaceRecords, made.Workspace)
		for i := range s.WorkspaceRecords[at].Sources {
			source := &s.WorkspaceRecords[at].Sources[i]
			if source.ID == updatedID {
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

func TestWorkspaceOperationSourceRecoveryDoesNotMistakeTheOldNameForAnUpdate(t *testing.T) {
	a := onComputer(t, t.TempDir())
	root := filepath.Join(t.TempDir(), "created")
	review, err := a.PlanWorkspaceOperation(WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "create", Target: root, CreateFolder: true}, Package: operationPackage(t, 1, "first")})
	if err != nil {
		t.Fatal(err)
	}
	made, err := a.BeginWorkspaceOperation("rename-base", review.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	record, _ := a.workspaceSourceRecord(made.Workspace)
	var document map[string]any
	_ = json.Unmarshal(operationPackage(t, 2, "first"), &document)
	document["sources"].([]any)[0].(map[string]any)["name"] = "Renamed Handbook"
	bytes, _ := json.Marshal(document)
	yes := true
	plan, err := a.PlanWorkspaceOperation(WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "update", Target: made.Workspace, Choices: map[string]workspaceops.Choice{"handbook": {Include: &yes}}}, Package: bytes})
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := workspaces.ReadTemplate(bytes)
	if err != nil {
		t.Fatal(err)
	}
	var source workspaceops.PlannedItem
	for _, item := range plan.Items {
		if item.ID == "handbook" {
			source = item
		}
	}
	r := workspaceops.Record{ID: "rename-update", Workspace: made.Workspace}
	result, err := a.reconcileWorkspaceOperation(context.Background(), r, source, pkg)
	if err != nil || result.State != "pending" {
		t.Fatalf("unchanged old name mistaken for an applied update: %+v %v", result, err)
	}
	if record.Template.Items["handbook"].Operation != "rename-base" {
		t.Fatal("fixture did not retain its original receipt")
	}
	oldID := record.Template.Items["handbook"].Resource
	var alias string
	for _, item := range record.Sources {
		if item.ID == oldID {
			alias = item.MountAlias
		}
	}
	finished, err := a.BeginWorkspaceOperation("rename-update", plan.Digest, plan.Actions[0].Token)
	if err != nil || finished.State != "finished" {
		t.Fatalf("label update: %+v %v", finished, err)
	}
	updated, _ := a.workspaceSourceRecord(made.Workspace)
	if updated.Template.Items["handbook"].Resource != oldID {
		t.Fatal("label-only update rotated its mount ID")
	}
	for _, item := range updated.Sources {
		if item.ID == oldID && (item.Name != "Renamed Handbook" || item.MountAlias == alias) {
			t.Fatalf("label update lost identity: %+v", item)
		}
	}
	if err := a.updateSettings(func(s *Settings) error {
		at := workspaces.Index(s.WorkspaceRecords, made.Workspace)
		for i := range s.WorkspaceRecords[at].Sources {
			item := &s.WorkspaceRecords[at].Sources[i]
			if item.ID == oldID {
				item.Name = "Later personal label"
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	result, err = a.reconcileWorkspaceOperation(context.Background(), r, source, pkg)
	if err != nil || result.State != "succeeded" {
		t.Fatalf("atomic receipt lost after later edit: %+v %v", result, err)
	}
}

func TestWorkspaceOperationReplacementPreservesEqualLabelAliases(t *testing.T) {
	records := []WorkspaceRecord{{ID: "workspace", Name: "Example", Sources: []WorkspaceSource{{ID: "a", Name: "Same"}, {ID: "b", Name: "Same"}}}}
	if err := ensureWorkspaceMountAliases(records); err != nil {
		t.Fatal(err)
	}
	first, second := records[0].Sources[0].MountAlias, records[0].Sources[1].MountAlias
	records[0].Sources[0].ID = "z"
	records[0].Sources[0].AliasKey = "a"
	if err := ensureWorkspaceMountAliases(records); err != nil {
		t.Fatal(err)
	}
	if records[0].Sources[0].MountAlias != first || records[0].Sources[1].MountAlias != second {
		t.Fatalf("replacement moved another source's alias: %+v", records)
	}
}

func TestWorkspaceOperationListTargetIdentity(t *testing.T) {
	a := onComputer(t, t.TempDir())
	root := filepath.Join(t.TempDir(), "Selected Folder")
	review, err := a.PlanWorkspaceOperation(WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "create", Target: root, CreateFolder: true}, Package: operationPackage(t, 1, "first")})
	if err != nil {
		t.Fatal(err)
	}
	created, err := a.BeginWorkspaceOperation("list-example", review.Plan.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, target string) {
		t.Helper()
		records, err := a.ListWorkspaceOperations(target)
		if err != nil || len(records) != 1 || records[0].ID != created.Record.ID {
			t.Fatalf("list %q: %+v %v", target, records, err)
		}
	}
	t.Run("existing workspace", func(t *testing.T) {
		if _, err := a.PlanWorkspaceOperation(WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "create", Target: root}, Package: operationPackage(t, 1, "first")}); err == nil {
			t.Fatal("expected existing workspace rejection")
		}
		check(t, root)
	})
	t.Run("trailing separator", func(t *testing.T) { check(t, root+string(filepath.Separator)) })
	t.Run("workspace ID", func(t *testing.T) { check(t, created.Record.Workspace) })
	if runtime.GOOS == "windows" {
		t.Run("case and separators", func(t *testing.T) { check(t, strings.ToUpper(filepath.ToSlash(root))) })
	}
	t.Run("link", func(t *testing.T) {
		alias := filepath.Join(t.TempDir(), "alias")
		if err := os.Symlink(root, alias); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		check(t, alias)
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
		records, err := a.ListWorkspaceOperations(alias)
		var problem *workspaceops.Problem
		if !errors.As(err, &problem) || problem.Code != "invalid_target" || records != nil {
			t.Fatalf("broken link: %+v %v", records, err)
		}

		if _, err := normalizeWorkspaceOperation(workspaceops.PlanRequest{Kind: "create", Target: alias}); err == nil {
			t.Fatal("planning accepted a broken link")
		}
		if err := os.Remove(alias); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(alias, []byte("replacement"), 0600); err != nil {
			t.Fatal(err)
		}
		if records, err := a.ListWorkspaceOperations(alias); err == nil || records != nil {
			t.Fatalf("replaced link: %+v %v", records, err)
		}
	})
}

func TestWorkspaceOperationListRejectsUnresolvableTargets(t *testing.T) {
	a := onComputer(t, t.TempDir())
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("example"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"relative-folder", file, filepath.Join(file, "child"), filepath.Join(t.TempDir(), "missing")} {
		records, err := a.ListWorkspaceOperations(target)
		var problem *workspaceops.Problem
		if !errors.As(err, &problem) || problem.Code != "invalid_target" || records != nil {
			t.Errorf("unresolvable %q: %+v %v", target, records, err)
		}
	}
}

func TestWorkspaceOperationListRecoversBeforeFolderCreation(t *testing.T) {
	a := onComputer(t, t.TempDir())
	root := filepath.Join(t.TempDir(), "not-created")
	req, err := normalizeWorkspaceOperation(workspaceops.PlanRequest{Kind: "create", Target: root})
	if err != nil {
		t.Fatal(err)
	}
	journal := workspaceops.Journal{Dir: filepath.Join(configDir(), "operations")}
	if _, err := journal.Begin(workspaceops.Record{ID: "before-folder", Kind: "create", Target: req.Target, Admission: req.Target, PlanDigest: "example"}); err != nil {
		t.Fatal(err)
	}
	records, err := a.ListWorkspaceOperations(root)
	if err != nil || len(records) != 1 {
		t.Fatalf("interrupted folder creation: %+v %v", records, err)
	}
}
