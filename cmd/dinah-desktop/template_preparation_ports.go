package main

import (
	"context"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"studio/internal/bus"
	"studio/internal/judge"
	"studio/internal/layout"
	"studio/internal/providers"
	"studio/internal/templateprep"
	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

// preparationRoles is the Roles port of a preparation service: the roles of a
// workspace's teams, by the inventory's role item IDs, and saving a role's
// description (its remit).
type preparationRoles struct{ a *App }

// preparationJudge is the Judge port of a preparation service.
type preparationJudge struct{ a *App }

// preparationWorkspace is the registered workspace with this ID, and the
// teams' metadata on the bus.
func (a *App) preparationWorkspace(ctx context.Context, workspaceID string) (workspaces.Record, bus.TemplatePreparationView, error) {
	a.mu.Lock()
	var record workspaces.Record
	found := 0
	for _, candidate := range a.settings.WorkspaceRecords {
		if candidate.ID == workspaceID {
			found++
			record = workspaces.Copy([]workspaces.Record{{ID: candidate.ID, PrimarySourceID: candidate.PrimarySourceID, ExecutionPath: candidate.ExecutionPath, Sources: candidate.Sources}})[0]
		}
	}
	a.mu.Unlock()
	if found != 1 {
		return record, bus.TemplatePreparationView{}, &workspaceops.Problem{Code: "workspace_unavailable", Reason: "Choose an existing registered workspace."}
	}
	metadata, opened, err := a.preparationMetadata(ctx)
	if err != nil || !opened {
		return record, metadata, &workspaceops.Problem{Code: "team_metadata_unavailable", Reason: "The teams' saved data could not be read."}
	}
	return record, metadata, nil
}

// preparationRoleBusIDs maps each role item ID of a workspace's teams to the
// role's bus identity, walking the teams as the inventory does.
func (a *App) preparationRoleBusIDs(record workspaces.Record, metadata bus.TemplatePreparationView) map[string]string {
	sessions := map[string]bus.Session{}
	children := map[string][]string{}
	for _, row := range metadata.Sessions {
		sessions[row.ID] = row
	}
	for _, row := range metadata.Members {
		children[row.Lead] = append(children[row.Lead], row.Session)
	}
	out := map[string]string{}
	for root := range children {
		row, ok := sessions[root]
		if !ok || !layout.SamePath(row.WorkspacePath, workspaces.ExecutionPath(record)) {
			continue
		}
		seen := map[string]bool{}
		var visit func(string)
		visit = func(id string) {
			if seen[id] {
				return
			}
			seen[id] = true
			if _, ok := sessions[id]; !ok {
				return
			}
			out[a.preparationItemID("role", record.ID+"\x00"+root+"\x00"+id)] = id
			for _, child := range children[id] {
				visit(child)
			}
		}
		visit(root)
	}
	return out
}

func (p preparationRoles) List(ctx context.Context, workspaceID string) ([]templateprep.PreparationRole, error) {
	record, metadata, err := p.a.preparationWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	teams, err := p.a.projectPreparationTeams(record, metadata)
	if err != nil {
		return nil, err
	}
	var out []templateprep.PreparationRole
	for _, team := range teams {
		all := append([]workspaces.TemplateRole{team.Team.Lead}, team.Team.Members...)
		directs := map[string][]string{}
		for _, role := range all {
			if role.Lead != "" {
				directs[role.Lead] = append(directs[role.Lead], role.ID)
			}
		}
		for _, role := range all {
			if role.ID == "" {
				continue
			}
			sort.Strings(directs[role.ID])
			out = append(out, templateprep.PreparationRole{ID: role.ID, Title: role.Title, Lead: role.Lead, Directs: directs[role.ID], Remit: role.Remit, SettingsFrom: team.SettingsFrom[role.ID]})
		}
	}
	return out, nil
}

func (p preparationRoles) SaveRemit(ctx context.Context, workspaceID, roleID, remit string) error {
	text := strings.TrimSpace(remit)
	if text == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 32768 {
		return errors.New("a role description is plain text of at most 32768 characters")
	}
	record, metadata, err := p.a.preparationWorkspace(ctx, workspaceID)
	if err != nil {
		return err
	}
	chat, ok := p.a.preparationRoleBusIDs(record, metadata)[roleID]
	if !ok {
		return &workspaceops.Problem{Code: "unknown_role", Reason: "The role is not in a team of this workspace."}
	}
	return p.a.busHost().With(func(b *bus.Bus) error { return b.SetRoleRemit(ctx, chat, chat, text) })
}

// preparationEvidenceLimit is the most bytes of what a role said that Evidence
// returns.
const preparationEvidenceLimit = 64 << 10

// Evidence is what a role has been told and has said: the brief its lead
// posted when it started it, empty when it has none, and what it then said to
// its team, oldest first, the newest messages that fit maxBytes.
func (p preparationRoles) Evidence(ctx context.Context, workspaceID, roleID string, maxBytes int) (string, []string, error) {
	if maxBytes < 1 || maxBytes > preparationEvidenceLimit {
		return "", nil, errors.New("a role's evidence is limited to between 1 and 65536 bytes")
	}
	record, metadata, err := p.a.preparationWorkspace(ctx, workspaceID)
	if err != nil {
		return "", nil, err
	}
	chat, ok := p.a.preparationRoleBusIDs(record, metadata)[roleID]
	if !ok {
		return "", nil, &workspaceops.Problem{Code: "unknown_role", Reason: "The role is not in a team of this workspace."}
	}
	var brief string
	var said []string
	err = p.a.busHost().With(func(b *bus.Bus) error {
		lead, _, err := b.LeadOf(ctx, chat)
		if err != nil {
			return err
		}
		var after int64
		if lead != "" {
			if start, ok := startBrief(ctx, b, lead, chat); ok {
				brief, after = start.Text, start.Message
			}
		}
		said, err = b.RoleSaid(ctx, chat, after, maxBytes)
		return err
	})
	if err != nil {
		return "", nil, err
	}
	return brief, said, nil
}

func (p preparationJudge) For(_ context.Context, kind string) (*judge.Judges, bool, error) {
	set, err := p.a.judgesForCall(kind)
	if err != nil {
		return nil, false, err
	}
	return set, p.a.judgeIsLocal(), nil
}

// judgeIsLocal says whether the judge the person chose runs on this computer.
func (a *App) judgeIsLocal() bool {
	a.judging.mu.Lock()
	id := a.judging.cur.Provider
	a.judging.mu.Unlock()
	if id == "" {
		if ids := a.judgeProviders(); len(ids) > 0 {
			id = ids[0]
		}
	}
	return providers.Registry[id].JudgeLocal
}
