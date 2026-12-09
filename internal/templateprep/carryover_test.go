package templateprep

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"studio/internal/resource/localfs"
	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

func previousPackage(t *testing.T, id string) []byte {
	t.Helper()
	sum := sha256.Sum256([]byte("hello"))
	role := func(id, lead, title string) map[string]any {
		r := map[string]any{"id": id, "title": title, "remit": "Invented work.", "provider": "codex"}
		if lead != "" {
			r["lead"] = lead
		}
		return r
	}
	doc := map[string]any{"format": "dinah-workspace-template", "version": 1, "id": id, "revision": 1, "title": "Invented starter",
		"sources": []any{map[string]any{"id": "old-src", "kind": "web", "name": "Old name", "locator": map[string]any{"url": "https://example.invalid/a", "page": 1}}},
		"folder":  map[string]any{"files": []any{map[string]any{"id": "old-notes", "path": "notes.md", "sha256": hex.EncodeToString(sum[:]), "size": 5, "text": "hello"}}},
		"team": map[string]any{"lead": role("old-lead", "", "Lead"), "members": []any{
			role("old-a", "old-lead", "Analyst"), role("old-b", "old-a", "Writer"), role("old-c", "old-lead", "Old name"),
			role("old-d", "old-a", "Mover"), role("old-e", "old-b", "Gone")},
			"groups": []any{map[string]any{"id": "old-room", "title": "Room", "members": []any{"old-lead", "old-a"}}}}}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func carryoverService(t *testing.T, team workspaces.TemplateTeam) *Service {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{"notes.md": "hello", "new.md": "new"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	observation := Observation{Mapping: "mapping1", MetadataRevision: "metadata1", Folder: &localfs.Folder{Root: root},
		Sources: []SourceCandidate{{Key: "private-source", Source: workspaces.TemplateSource{ID: "local-src", Kind: "web", Name: "New name",
			Locator: map[string]json.RawMessage{"page": json.RawMessage(`1`), "url": json.RawMessage(` "https://example.invalid/a" `)}}}},
		Teams: []TeamCandidate{{Key: "private-team", Title: "Lead", Team: team}}}
	s := NewService(context.Background(), func(context.Context, string) (Observation, error) { return observation, nil })
	t.Cleanup(func() { _ = s.Shutdown(context.Background()) })
	return s
}

func role(id, lead, title string) workspaces.TemplateRole {
	return workspaces.TemplateRole{ID: id, Lead: lead, Title: title, Remit: "Invented work.", Provider: "codex"}
}

// An inventory started with the previous revision's package keeps that
// revision's item IDs for the files, sources, roles and groups that match.
func TestInventoryKeepsItemIDsFromThePreviousPackage(t *testing.T) {
	team := workspaces.TemplateTeam{Lead: role("lead", "", "Lead, renamed"), Members: []workspaces.TemplateRole{
		role("a", "lead", "Analyst"), role("b", "a", "Writer"), role("m", "lead", "Mover"), role("c", "lead", "New name"), role("z", "c", "Renamed and moved")},
		Groups:  []workspaces.TemplateGroup{{ID: "room", Title: "Room", Members: []string{"lead", "a"}}},
		Budgets: []json.RawMessage{json.RawMessage(`{"lead":"lead","allowances":[]}`)}}
	s := carryoverService(t, team)
	ctx := context.Background()
	first, err := s.Inventory(ctx, TemplateInventoryRequest{WorkspaceID: "workspace", TemplateID: "example.starter", PreviousPackage: previousPackage(t, "example.starter")})
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, row := range first.Files {
		files[row.RelativePath] = row.ItemID
	}
	if files["notes.md"] != "old-notes" || files["new.md"] != fileItemID("new.md", false) {
		t.Errorf("files: %v", files)
	}
	if len(first.Sources) != 1 || first.Sources[0].Source.ID != "old-src" {
		t.Errorf("source matched by kind and locator: %+v", first.Sources)
	}
	view, err := s.Inventory(ctx, TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: first.Freshness, LeadHandle: first.Teams[0].Handle})
	if err != nil || view.Team == nil {
		t.Fatalf("select lead: %+v %v", view, err)
	}
	got := map[string][2]string{view.Team.Lead.Title: {view.Team.Lead.ID, ""}}
	for _, m := range view.Team.Members {
		got[m.Title] = [2]string{m.ID, m.Lead}
	}
	want := map[string][2]string{
		"Lead, renamed":     {"old-lead", ""},
		"Analyst":           {"old-a", "old-lead"}, // same title under the matched lead
		"Writer":            {"old-b", "old-a"},
		"Mover":             {"old-d", "old-lead"}, // moved, matched by its unique title
		"New name":          {"old-c", "old-lead"}, // renamed in place
		"Renamed and moved": {"z", "old-c"},        // reads as removed and added
	}
	for title, w := range want {
		if got[title] != w {
			t.Errorf("%s: got %v, want %v", title, got[title], w)
		}
	}
	g := view.Team.Groups
	if len(g) != 1 || g[0].ID != "old-room" || g[0].Members[0] != "old-lead" || g[0].Members[1] != "old-a" {
		t.Errorf("group: %+v", g)
	}
	var budget struct{ Lead string }
	if len(view.Team.Budgets) != 1 || json.Unmarshal(view.Team.Budgets[0], &budget) != nil || budget.Lead != "old-lead" {
		t.Errorf("budget lead: %s", view.Team.Budgets)
	}
}

// A role that already has a previous ID keeps it, and no other role takes
// that ID by its title.
func TestInventoryOwnIDOutranksATitleMatch(t *testing.T) {
	team := workspaces.TemplateTeam{Lead: role("old-lead", "", "Lead"), Members: []workspaces.TemplateRole{
		role("old-a", "old-lead", "Analyst"), role("old-b", "old-a", "Writer"), role("old-c", "old-a", "Fresh"), role("y", "old-lead", "Old name")}}
	s := carryoverService(t, team)
	ctx := context.Background()
	first, err := s.Inventory(ctx, TemplateInventoryRequest{WorkspaceID: "workspace", TemplateID: "example.starter", PreviousPackage: previousPackage(t, "example.starter")})
	if err != nil {
		t.Fatal(err)
	}
	view, err := s.Inventory(ctx, TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: first.Freshness, LeadHandle: first.Teams[0].Handle})
	if err != nil || view.Team == nil {
		t.Fatalf("select lead: %v", err)
	}
	seen := map[string]bool{}
	for _, m := range append([]workspaces.TemplateRole{view.Team.Lead}, view.Team.Members...) {
		if seen[m.ID] {
			t.Errorf("ID %s given twice", m.ID)
		}
		seen[m.ID] = true
		if (m.Title == "Fresh" && m.ID != "old-c") || (m.Title == "Old name" && m.ID != "y") {
			t.Errorf("%s has ID %s; the role whose own ID is old-c keeps it", m.Title, m.ID)
		}
	}
}

func TestInventoryRefusesAPreviousPackageItCannotUse(t *testing.T) {
	s := carryoverService(t, workspaces.TemplateTeam{Lead: role("lead", "", "Lead")})
	ctx := context.Background()
	code := func(err error) string {
		var p *workspaceops.Problem
		if errors.As(err, &p) {
			return p.Code
		}
		return ""
	}
	cases := []struct {
		name string
		in   TemplateInventoryRequest
		want string
	}{
		{"another starter", TemplateInventoryRequest{TemplateID: "example.starter", PreviousPackage: previousPackage(t, "example.other")}, "previous_package_mismatch"},
		{"not a package", TemplateInventoryRequest{TemplateID: "example.starter", PreviousPackage: []byte("not a package")}, "previous_package_invalid"},
		{"package alone", TemplateInventoryRequest{PreviousPackage: previousPackage(t, "example.starter")}, "invalid_request"},
		{"starter ID alone", TemplateInventoryRequest{TemplateID: "example.starter"}, "invalid_request"},
	}
	for _, c := range cases {
		c.in.WorkspaceID = "workspace"
		if _, err := s.Inventory(ctx, c.in); code(err) != c.want {
			t.Errorf("%s: got %v, want %s", c.name, err, c.want)
		}
	}
	first, err := s.Inventory(ctx, TemplateInventoryRequest{WorkspaceID: "workspace"})
	if err != nil {
		t.Fatal(err)
	}
	later := TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: first.Freshness, TemplateID: "example.starter", PreviousPackage: previousPackage(t, "example.starter")}
	if _, err := s.Inventory(ctx, later); code(err) != "previous_package_fixed" {
		t.Errorf("later call: got %v", err)
	}
}
