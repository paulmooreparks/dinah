package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"studio/internal/bus"
	"studio/internal/templateprep"
)

// preparationTeamApp is a window with one registered workspace and a team of
// an invented lead, whose chat is known, and an invented member with no chat.
func preparationTeamApp(t *testing.T) (*App, *bus.TemplatePreparationView, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "sample.txt"), []byte("invented"), 0600); err != nil {
		t.Fatal(err)
	}
	a := onComputer(t, root)
	a.settings.WorkspaceRecords = []WorkspaceRecord{{ID: "explicit", ExecutionPath: root, PrimarySourceID: "local", Sources: []WorkspaceSource{{ID: "local", Kind: "local-folder", Path: root}}}}
	a.settings.BusSessions = map[string]string{"lead-chat": "private-lead"}
	a.settings.SessionProviders = map[string]string{"lead-chat": "codex"}
	metadata := &bus.TemplatePreparationView{
		Sessions:   []bus.Session{{ID: "private-lead", WorkspacePath: root, Title: "Invented lead"}, {ID: "private-member", WorkspacePath: root, Title: "Invented member"}},
		Members:    []bus.TeamMember{{Session: "private-member", Lead: "private-lead", Remit: "Stored member remit"}},
		RoleRemits: []bus.TemplatePreparationRoleRemit{{Session: "private-lead", Remit: "Stored lead remit"}},
	}
	svc := a.preparationService()
	t.Cleanup(func() { _ = svc.Shutdown(context.Background()) })
	a.templatePreparation.metadata = func(context.Context) (bus.TemplatePreparationView, bool, error) { return *metadata, true, nil }
	return a, metadata, root
}

// A role whose settings the window cannot resolve, as a member with no chat,
// is given settings by a product's registered source, which is shown the
// lead's; without a source it stays unresolved, and the finding says which
// role it is by its title.
func TestAnUnresolvedRolesSettingsComeFromAProductSource(t *testing.T) {
	a, _, _ := preparationTeamApp(t)
	// A product that registers a source is linked into the test, so the case without one removes it first.
	defer templateprep.SetRoleSettingsSourceForTest(nil)()
	unresolved := func() *templateprep.TemplateInventoryFinding {
		view, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit"})
		if err != nil || len(view.Teams) != 1 {
			t.Fatalf("team: %+v %v", view, err)
		}
		for _, f := range view.Findings {
			if f.Code == "unresolved_role_settings" {
				return &f
			}
		}
		return nil
	}
	if f := unresolved(); f == nil || f.Title != "Invented member" {
		t.Fatalf("without a source the member is not reported unresolved by its title: %+v", f)
	}
	var asked templateprep.RoleSettingsQuery
	restore := templateprep.SetRoleSettingsSourceForTest(func(q templateprep.RoleSettingsQuery) (templateprep.RoleSettings, bool) {
		asked = q
		if q.Lead == nil {
			return templateprep.RoleSettings{}, false
		}
		return *q.Lead, true
	})
	defer restore()
	if f := unresolved(); f != nil {
		t.Fatalf("a supplied role is still unresolved: %+v", f)
	}
	if asked.Title != "Invented member" || asked.Lead == nil || asked.Lead.Provider != "codex" {
		t.Fatalf("the source was asked %+v", asked)
	}
}

// The Roles port lists a workspace's roles by the inventory's item IDs, with
// title, lead, directs and remit, and saves a role's description to the bus.
func TestThePreparationRolesPortListsAndSavesRoles(t *testing.T) {
	a, _, root := preparationTeamApp(t)
	ctx := context.Background()
	roles, err := preparationRoles{a}.List(ctx, "explicit")
	if err != nil || len(roles) != 2 {
		t.Fatalf("roles: %+v %v", roles, err)
	}
	lead, member := roles[0], roles[1]
	if lead.Title != "Invented lead" || lead.Lead != "" || len(lead.Directs) != 1 || lead.Directs[0] != member.ID || lead.Remit != "Stored lead remit" {
		t.Fatalf("lead: %+v", lead)
	}
	if member.Title != "Invented member" || member.Lead != lead.ID || member.Remit != "Stored member remit" {
		t.Fatalf("member: %+v", member)
	}
	if err := (preparationRoles{a}).SaveRemit(ctx, "explicit", "no-such-role", "Text"); err == nil {
		t.Fatal("a role outside the workspace's teams was saved")
	}
	err = a.busHost().With(func(b *bus.Bus) error {
		_, err := b.RegisterSession(ctx, "private-member", root, "Invented member")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := (preparationRoles{a}).SaveRemit(ctx, "explicit", member.ID, "  Revised member remit  "); err != nil {
		t.Fatal(err)
	}
	var saved string
	err = a.busHost().With(func(b *bus.Bus) error {
		var err error
		saved, err = b.Remit(ctx, "private-member")
		return err
	})
	if err != nil || saved != "Revised member remit" {
		t.Fatalf("saved remit %q %v", saved, err)
	}
}

// The Roles port marks where each role's settings came from: the lead's from
// its own chat, the member's from the product's source, and none when they
// were not resolved.
func TestThePreparationRolesPortSaysWhereARolesSettingsCameFrom(t *testing.T) {
	a, _, _ := preparationTeamApp(t)
	ctx := context.Background()
	// A product that registers a source is linked into the test, so the case without one removes it first.
	defer templateprep.SetRoleSettingsSourceForTest(nil)()
	from := func() (string, string) {
		roles, err := preparationRoles{a}.List(ctx, "explicit")
		if err != nil || len(roles) != 2 {
			t.Fatalf("roles: %+v %v", roles, err)
		}
		return roles[0].SettingsFrom, roles[1].SettingsFrom
	}
	if lead, member := from(); lead != templateprep.SettingsFromChat || member != "" {
		t.Fatalf("without a source the settings came from %q and %q", lead, member)
	}
	restore := templateprep.SetRoleSettingsSourceForTest(func(q templateprep.RoleSettingsQuery) (templateprep.RoleSettings, bool) {
		if q.Lead == nil {
			return templateprep.RoleSettings{}, false
		}
		return *q.Lead, true
	})
	defer restore()
	if lead, member := from(); lead != templateprep.SettingsFromChat || member != templateprep.SettingsFromSource {
		t.Fatalf("with a source the settings came from %q and %q", lead, member)
	}
}

// The Roles port gives a role's evidence: the brief its lead started it with,
// and what it then said to its team, within the byte limit.
func TestThePreparationRolesPortGivesARolesEvidence(t *testing.T) {
	a, _, root := preparationTeamApp(t)
	ctx := context.Background()
	err := a.busHost().With(func(b *bus.Bus) error {
		lead, err := b.RegisterSession(ctx, "private-lead", root, "Invented lead")
		if err != nil {
			return err
		}
		member, err := b.RegisterSession(ctx, "private-member", root, "Invented member")
		if err != nil {
			return err
		}
		group, err := b.SetLeadWithRemit(ctx, member.ID, lead.ID, "Stored member remit")
		if err != nil {
			return err
		}
		send := func(from bus.Session, text string, mentions ...string) error {
			_, err := b.SendMentioning(ctx, bus.Sender{Session: &from}, "#"+group, text, nil, 0, mentions)
			return err
		}
		if err := send(member, "Said before the brief."); err != nil {
			return err
		}
		if err := b.TeamStartLine(ctx, lead.ID, group, "Invented member: Count the invented crates."); err != nil {
			return err
		}
		for _, step := range []func() error{
			func() error { return send(lead, "Count the invented crates.\nAll of them.", member.ID) },
			func() error { return send(member, "There are twelve invented crates.") },
			func() error { return send(member, "Two are empty.") },
		} {
			if err := step(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	roles, err := preparationRoles{a}.List(ctx, "explicit")
	if err != nil || len(roles) != 2 {
		t.Fatalf("roles: %+v %v", roles, err)
	}
	brief, said, err := preparationRoles{a}.Evidence(ctx, "explicit", roles[1].ID, 6000)
	if err != nil || brief != "Count the invented crates.\nAll of them." || len(said) != 2 || said[0] != "There are twelve invented crates." || said[1] != "Two are empty." {
		t.Fatalf("the member's evidence: %q %q %v", brief, said, err)
	}
	if _, said, err = (preparationRoles{a}).Evidence(ctx, "explicit", roles[1].ID, len("Two are empty.")); err != nil || len(said) != 1 || said[0] != "Two are empty." {
		t.Fatalf("within the limit: %q %v", said, err)
	}
	if brief, _, err = (preparationRoles{a}).Evidence(ctx, "explicit", roles[0].ID, 6000); err != nil || brief != "" {
		t.Fatalf("the lead has a brief %q %v", brief, err)
	}
	for _, bad := range []struct {
		role  string
		limit int
	}{{"no-such-role", 6000}, {roles[1].ID, 0}, {roles[1].ID, 1 << 20}} {
		if _, _, err := (preparationRoles{a}).Evidence(ctx, "explicit", bad.role, bad.limit); err == nil {
			t.Fatalf("evidence was given for %+v", bad)
		}
	}
}
