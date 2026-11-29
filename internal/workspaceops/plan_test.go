package workspaceops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"studio/internal/workspaces"
)

func stockPackage(t *testing.T, body string) *workspaces.TemplatePackage {
	t.Helper()
	hash := sha256.Sum256([]byte(body))
	doc := map[string]any{"format": "dinah-workspace-template", "version": 1, "id": "example", "revision": 2, "title": "Example", "folder": map[string]any{"files": []any{map[string]any{"id": "stock", "path": "notes.txt", "sha256": hex.EncodeToString(hash[:]), "size": len(body), "text": body}}}}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	p, err := workspaces.ReadTemplate(b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlanDigestBindsObservedConflictsAndChoice(t *testing.T) {
	pkg := stockPackage(t, "incoming")
	req := PlanRequest{Kind: "create", Target: "target", Name: "Example"}
	env := Environment{Target: "target", Root: "root", RootExists: true, Files: map[string]FileObservation{"notes.txt": {Exists: true, Revision: "existing", Text: true}}}
	first, err := BuildPlan(context.Background(), req, pkg, env)
	if err != nil {
		t.Fatal(err)
	}
	file := first.Items[1]
	if file.Classification != "conflict" || file.Action != "keep" {
		t.Fatalf("conflict default: %+v", file)
	}
	same, err := BuildPlan(context.Background(), req, pkg, env)
	if err != nil || same.Digest != first.Digest {
		t.Fatal("identical plan has another digest")
	}
	env.Files["notes.txt"] = FileObservation{Exists: true, Revision: "changed", Text: true}
	changed, err := BuildPlan(context.Background(), req, pkg, env)
	if err != nil || changed.Digest == first.Digest {
		t.Fatal("changed disk precondition kept digest")
	}
	env.Files["notes.r2.txt"] = FileObservation{}
	req.Choices = map[string]Choice{"stock": {Conflict: "beside"}}
	beside, err := BuildPlan(context.Background(), req, pkg, env)
	if err != nil {
		t.Fatal(err)
	}
	if beside.Items[1].Key != "notes.r2.txt" || beside.Items[1].Action != "create" || beside.Digest == changed.Digest {
		t.Fatalf("beside plan: %+v", beside.Items[1])
	}
}

func TestPlanUpdateReplacementRequiresUnchangedAppliedText(t *testing.T) {
	pkg := stockPackage(t, "incoming")
	req := PlanRequest{Kind: "update", Target: "workspace", Choices: map[string]Choice{"stock": {Conflict: "replace"}}}
	env := Environment{Target: "workspace", Root: "root", RootExists: true, Workspace: "workspace", Applied: map[string]AppliedItem{"stock": {Key: "notes.txt", Revision: "before"}}, Files: map[string]FileObservation{"notes.txt": {Exists: true, Revision: "before", Text: true}}}
	p, err := BuildPlan(context.Background(), req, pkg, env)
	if err != nil {
		t.Fatal(err)
	}
	if p.Items[0].Action != "replace" || p.Items[0].Classification != "unchanged-since-applied" {
		t.Fatalf("safe replacement: %+v", p.Items[0])
	}
	env.Files["notes.txt"] = FileObservation{Exists: true, Revision: "edited", Text: true}
	p, err = BuildPlan(context.Background(), req, pkg, env)
	if err != nil {
		t.Fatal(err)
	}
	if p.Items[0].Code != "conflict" {
		t.Fatal("edited local file may be replaced")
	}
	env.Files["notes.txt"] = FileObservation{Exists: true, Revision: "before", Text: false}
	p, err = BuildPlan(context.Background(), req, pkg, env)
	if err != nil {
		t.Fatal(err)
	}
	if p.Items[0].Code != "binary_replace" {
		t.Fatal("binary file may be replaced through text API")
	}
}

func TestPlanDoesNotRecreateAnExcludedParent(t *testing.T) {
	pkg := stockPackage(t, "incoming")
	pkg.Template.Folder.Directories = []string{"notes"}
	pkg.Template.Folder.Files[0].Path = "notes/readme.txt"
	no := false
	p, err := BuildPlan(context.Background(), PlanRequest{Kind: "create", Target: "target", Choices: map[string]Choice{"directory:notes": {Include: &no}}}, pkg, Environment{Target: "target", Root: "root", RootExists: true, Files: map[string]FileObservation{"notes": {}, "notes/readme.txt": {}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range p.Items {
		if item.Kind == "file" && item.Code != "parent_not_selected" {
			t.Fatalf("excluded directory can be recreated: %+v", item)
		}
	}
}
