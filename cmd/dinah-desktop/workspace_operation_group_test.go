package main

import (
	"context"
	"testing"

	"studio/internal/bus"
	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

// The group chat of a starter's team takes the starter's title, with the new workspace's name in brackets when that
// title is already a group chat on this computer, and a number after the name when that is taken too.
func TestATeamGroupWhoseTitleIsTakenIsMadeWithTheWorkspaceNameAfterIt(t *testing.T) {
	a, _ := providerTestApp(t)
	ctx := context.Background()
	if err := a.busHost().With(func(b *bus.Bus) error {
		if _, err := b.RegisterSession(ctx, "member-chat", t.TempDir(), "Northstar Lead"); err != nil {
			return err
		}
		_, _, err := b.CreateKeyedGroup(ctx, "other-origin", "Northstar Lead's team", []string{"member-chat"}, bus.NoTurnBudget)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	pkg := &workspaces.TemplatePackage{Template: workspaces.Template{Team: &workspaces.TemplateTeam{
		Lead:   workspaces.TemplateRole{ID: "role-lead", Title: "Northstar Lead"},
		Groups: []workspaces.TemplateGroup{{ID: "grp", Title: "Northstar Lead's team", Members: []string{"role-lead"}}},
	}}}
	record := func(id string) workspaceops.Record {
		return workspaceops.Record{ID: id, Name: "Northstar New", Target: t.TempDir(), Items: []workspaceops.Item{{ID: "role-lead", Kind: "role", Role: &workspaceops.RoleReceipt{BusID: "member-chat"}}}}
	}
	item := workspaceops.PlannedItem{ID: "grp", Kind: "group", Action: "group"}
	for _, want := range []string{"Northstar Lead's team (Northstar New)", "Northstar Lead's team (Northstar New 2)"} {
		got, err := a.applyOperationGroup(ctx, record("op-"+want), item, pkg)
		if err != nil || got.State != "succeeded" {
			t.Fatalf("%s: %+v %v", want, got, err)
		}
		found := false
		a.busHost().With(func(b *bus.Bus) error {
			rooms, err := b.Rooms(ctx)
			for _, r := range rooms {
				found = found || r.Title == want
			}
			return err
		})
		if !found {
			t.Fatalf("no group chat is titled %q", want)
		}
	}
}
