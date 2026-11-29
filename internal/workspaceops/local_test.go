package workspaceops

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalStepRefusesAFileThatAppearsAfterPlanning(t *testing.T) {
	root := t.TempDir()
	pkg := stockPackage(t, "incoming")
	env := Environment{Target: "target", Root: root, RootExists: true, Files: map[string]FileObservation{"notes.txt": {}}}
	p, err := BuildPlan(context.Background(), PlanRequest{Kind: "create", Target: "target"}, pkg, env)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "notes.txt"), []byte("person's later file"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = ApplyLocal(context.Background(), root, p.Items[1], pkg); err == nil {
		t.Fatal("late file overwritten")
	}
	b, _ := os.ReadFile(filepath.Join(root, "notes.txt"))
	if string(b) != "person's later file" {
		t.Fatal("late file changed")
	}
}

func TestLocalReceiptCanBeRecoveredFromTheIntendedHash(t *testing.T) {
	root := t.TempDir()
	pkg := stockPackage(t, "incoming")
	env := Environment{Target: "target", Root: root, RootExists: true, Files: map[string]FileObservation{"notes.txt": {}}}
	p, err := BuildPlan(context.Background(), PlanRequest{Kind: "create", Target: "target"}, pkg, env)
	if err != nil {
		t.Fatal(err)
	}
	item := p.Items[1]
	if _, err = ApplyLocal(context.Background(), root, item, pkg); err != nil {
		t.Fatal(err)
	}
	settled, err := ReconcileLocal(context.Background(), root, item)
	if err != nil || settled.State != "succeeded" {
		t.Fatalf("lost receipt: %+v %v", settled, err)
	}
	if err = os.WriteFile(filepath.Join(root, "notes.txt"), []byte("later edit"), 0600); err != nil {
		t.Fatal(err)
	}
	settled, err = ReconcileLocal(context.Background(), root, item)
	if err != nil || settled.State != "unknown" {
		t.Fatalf("edited result was guessed: %+v %v", settled, err)
	}
}
