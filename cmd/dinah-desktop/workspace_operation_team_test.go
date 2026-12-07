package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"testing"

	"studio/internal/bus"
	"studio/internal/workspaceops"
)

// teamOperationPackage is an invented template: a lead, a member under it, a
// nested member under that member, one group and a brief for the lead.
func teamOperationPackage(t *testing.T) []byte {
	t.Helper()
	role := func(id, lead, title string) map[string]any {
		r := map[string]any{"id": id, "title": title, "remit": title + " work.", "provider": "codex", "model": "invented-model"}
		if lead != "" {
			r["lead"] = lead
		}
		return r
	}
	lead := role("lead", "", "Lead")
	lead["brief"] = "Research the invented workspace."
	doc := map[string]any{"format": "dinah-workspace-template", "version": 1, "id": "example.team", "revision": 1, "title": "Team Workspace",
		"team": map[string]any{"lead": lead, "members": []any{role("nested", "member", "Nested"), role("member", "lead", "Member")},
			"groups": []any{map[string]any{"id": "review", "title": "Review Room", "members": []any{"lead", "nested"}}}}}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func teamOperationRequest(root, operation string) WorkspaceOperationRequest {
	yes := true
	return WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "create", Target: root, CreateFolder: true, Operation: operation,
		Choices: map[string]workspaceops.Choice{"lead": {Brief: &yes}}}}
}

// checkCreatedTeam proves the team exists exactly once: three chats, each
// placed under its planned lead, one group and one brief.
func checkCreatedTeam(t *testing.T, a *App, conn *testProviderConnection, view workspaceops.View, asked int) {
	t.Helper()
	if view.Record.State != "finished" {
		t.Fatalf("operation = %s: %+v", view.Record.State, view.Record.Items)
	}
	made := 0
	for _, call := range conn.calls.Snapshot() {
		if call.method == "session/new" {
			made++
		}
	}
	if made != asked {
		t.Fatalf("session/new calls = %d, want %d", made, asked)
	}
	roles := view.Roles
	if roles["lead"].Lead != "person" || roles["member"].Lead != "lead" || roles["nested"].Lead != "member" {
		t.Fatalf("placement receipts = %+v", roles)
	}
	if len(roles["member"].NotApplied) != 1 || roles["member"].NotApplied[0].ID != "model" || roles["member"].Program != "codex" {
		t.Fatalf("a requested model was not reported as not applied: %+v", roles["member"])
	}
	brief := ""
	for _, item := range view.Record.Items {
		if item.Kind == "brief" {
			brief = item.Resource
		}
	}
	briefID, err := strconv.ParseInt(brief, 10, 64)
	if err != nil {
		t.Fatalf("brief receipt = %q", brief)
	}
	err = a.busHost().With(func(b *bus.Bus) error {
		ctx := context.Background()
		for member, lead := range map[string]string{"member": "lead", "nested": "member"} {
			got, _, err := b.LeadOf(ctx, roles[member].BusID)
			if err != nil || got != roles[lead].BusID {
				t.Fatalf("%s reports to %q (%v), want %q", member, got, err, roles[lead].BusID)
			}
		}
		if remit, err := b.Remit(ctx, roles["lead"].BusID); err != nil || remit != "Lead work." {
			t.Fatalf("lead remit = %q, %v", remit, err)
		}
		rooms, err := b.Rooms(ctx)
		if err != nil {
			return err
		}
		review := 0
		for _, room := range rooms {
			if room.Title == "Review Room" {
				review++
			}
		}
		if review != 1 {
			t.Fatalf("Review Room groups = %d, want 1", review)
		}
		briefs := 0
		for id := int64(1); id <= briefID+50; id++ {
			if m, err := b.Message(ctx, id); err == nil && m.Text == "Research the invented workspace." {
				briefs++
			}
		}
		if briefs != 1 {
			t.Fatalf("briefs sent = %d, want 1", briefs)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A confirmed create makes the workspace, a chat for each role, its nested
// placement, its group and the lead's one brief, with no calling chat.
func TestWorkspaceOperationCreatesWorkspaceWithItsTeam(t *testing.T) {
	a, conn := providerTestApp(t)
	conn.newIDs = []string{"codex:lead", "codex:member", "codex:nested"}
	root := filepath.Join(t.TempDir(), "team-workspace")
	req := teamOperationRequest(root, "")
	req.Package = teamOperationPackage(t)
	review, err := a.PlanWorkspaceOperation(req)
	if err != nil {
		t.Fatal(err)
	}
	view, err := a.BeginWorkspaceOperation("team-create", review.Plan.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	checkCreatedTeam(t, a, conn, view, 3)
}

type operationCrash struct{}

// An operation interrupted after a step's effect but before its receipt is
// resumed without a second chat, group or brief.
func TestWorkspaceOperationResumesAfterACrashWithoutDuplicates(t *testing.T) {
	for _, point := range []string{"role-received", "group-made", "brief-sent"} {
		t.Run(point, func(t *testing.T) {
			a, conn := providerTestApp(t)
			conn.newIDs = []string{"codex:lead", "codex:member", "codex:nested"}
			fired := false
			previous := workspaceOperationCrash
			workspaceOperationCrash = func(at string) {
				// The member's chat is the second one made, so its placement
				// is interrupted after the lead's has finished.
				if at == point && !fired && (at != "role-received" || len(conn.calls.Snapshot()) > 0 && countNew(conn) == 2) {
					fired = true
					panic(operationCrash{})
				}
			}
			t.Cleanup(func() { workspaceOperationCrash = previous })
			root := filepath.Join(t.TempDir(), "team-workspace")
			req := teamOperationRequest(root, "")
			req.Package = teamOperationPackage(t)
			review, err := a.PlanWorkspaceOperation(req)
			if err != nil {
				t.Fatal(err)
			}
			func() {
				defer func() {
					if _, ok := recover().(operationCrash); !ok {
						t.Fatal("the operation was not interrupted")
					}
				}()
				_, _ = a.BeginWorkspaceOperation("team-crash", review.Plan.Digest, review.Actions[0].Token)
			}()
			interrupted, err := a.ReadWorkspaceOperation("team-crash")
			if err != nil || interrupted.Record.State != "running" {
				t.Fatalf("interrupted record = %+v, %v", interrupted.Record, err)
			}
			again := teamOperationRequest(root, "team-crash")
			again.Package = req.Package
			remaining, err := a.PlanWorkspaceOperation(again)
			if err != nil {
				t.Fatal(err)
			}
			view, err := a.ResumeWorkspaceOperation("team-crash", remaining.Plan.Digest, remaining.Actions[0].Token)
			if err != nil {
				t.Fatal(err)
			}
			checkCreatedTeam(t, a, conn, view, 3)
		})
	}
}

// A program that loses its connection while making a role's chat leaves the
// outcome unknown. Resume is withheld until the person settles the role, and
// the settled operation then completes the team.
func TestWorkspaceOperationWaitsForThePersonOnAnUnknownChat(t *testing.T) {
	a, conn := providerTestApp(t)
	conn.newIDs = []string{"codex:lead", "codex:member", "codex:nested"}
	conn.onNew = func() {
		if countNew(conn) == 1 {
			conn.newErr = errors.New("invented transport loss")
		}
	}
	root := filepath.Join(t.TempDir(), "team-workspace")
	req := teamOperationRequest(root, "")
	req.Package = teamOperationPackage(t)
	review, err := a.PlanWorkspaceOperation(req)
	if err != nil {
		t.Fatal(err)
	}
	view, err := a.BeginWorkspaceOperation("team-unknown", review.Plan.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	settle := ""
	for _, action := range view.Actions {
		if action.Kind == "resume" {
			t.Fatal("resume was offered while a chat step was unknown")
		}
		if action.Kind == "settle" && action.Item == "member" {
			settle = action.Token
		}
	}
	if view.Record.State != "needs-attention" || settle == "" {
		t.Fatalf("unknown chat step = %s, actions %+v", view.Record.State, view.Actions)
	}
	conn.newErr = nil
	if _, err := a.SettleOperationItem("team-unknown", "member", "not-made", "", settle); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SettleOperationItem("team-unknown", "member", "leave-out", "", settle); err == nil {
		t.Fatal("a second settlement was accepted")
	}
	again := teamOperationRequest(root, "team-unknown")
	again.Package = req.Package
	remaining, err := a.PlanWorkspaceOperation(again)
	if err != nil {
		t.Fatal(err)
	}
	view, err = a.ResumeWorkspaceOperation("team-unknown", remaining.Plan.Digest, remaining.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	checkCreatedTeam(t, a, conn, view, 4)
}

func countNew(conn *testProviderConnection) int {
	n := 0
	for _, call := range conn.calls.Snapshot() {
		if call.method == "session/new" {
			n++
		}
	}
	return n
}
