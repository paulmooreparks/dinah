package main

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"

	"studio/internal/bus"
	"studio/internal/layout"
	"studio/internal/templateprep"
	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

func (a *App) projectPreparationTeams(record workspaces.Record, metadata bus.TemplatePreparationView) ([]templateprep.TeamCandidate, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sessions := map[string]bus.Session{}
	children := map[string][]string{}
	remits := map[string]string{}
	for _, row := range metadata.Sessions {
		sessions[row.ID] = row
	}
	for _, row := range metadata.Members {
		children[row.Lead] = append(children[row.Lead], row.Session)
		remits[row.Session] = row.Remit
	}
	for lead := range children {
		sort.Strings(children[lead])
	}
	roots := []string{}
	for lead := range children {
		if row, ok := sessions[lead]; ok && layout.SamePath(row.WorkspacePath, workspaces.ExecutionPath(record)) {
			roots = append(roots, lead)
		}
	}
	sort.Strings(roots)
	result := []templateprep.TeamCandidate{}
	roleCount, groupCount, projectionBytes := 0, 0, 0
	var projectionErr error
	for _, root := range roots {
		candidate := templateprep.TeamCandidate{Key: root, Title: sessions[root].Title}
		roles := map[string]string{}
		seen := map[string]bool{}
		var visit func(string, string)
		visit = func(id, parent string) {
			if projectionErr != nil {
				return
			}
			roleCount++
			if roleCount > 2000 {
				projectionErr = &workspaceops.Problem{Code: "limit_exceeded", Reason: "The team projection exceeds its shared candidate limit."}
				return
			}
			portable := a.preparationItemID("role", record.ID+"\x00"+root+"\x00"+id)
			finding := func(code, reason string) {
				candidate.Findings = append(candidate.Findings, templateprep.TemplateInventoryFinding{ItemID: portable, Code: code, Reason: reason})
			}
			if seen[id] {
				finding("invalid_team_graph", "The team's stored hierarchy contains a repeated role or cycle.")
				return
			}
			seen[id] = true
			row, ok := sessions[id]
			if !ok || !layout.SamePath(row.WorkspacePath, workspaces.ExecutionPath(record)) {
				finding("unresolved_team_role", "A team role is unavailable in the selected workspace.")
				return
			}
			role := workspaces.TemplateRole{ID: portable, Title: row.Title, Lead: roles[parent], Remit: remits[id]}
			roles[id] = portable
			if strings.TrimSpace(role.Remit) == "" {
				finding("missing_stored_remit", "Team \""+candidate.Title+"\" has a role without a stored remit and cannot be selected.")
			}
			provider, model, options, resolved := a.preparationRoleSettings(id)
			role.Provider, role.Model, role.Options = provider, model, options
			encoded, encodeErr := json.Marshal(role)
			if encodeErr != nil || len(encoded) > (16<<20)-projectionBytes {
				projectionErr = &workspaceops.Problem{Code: "limit_exceeded", Reason: "The team projection exceeds its shared metadata byte limit."}
				return
			}
			projectionBytes += len(encoded)
			if !resolved {
				finding("unresolved_role_settings", "A team role has no unambiguous locally saved program settings.")
			}
			if id == root {
				candidate.Team.Lead = role
			} else {
				candidate.Team.Members = append(candidate.Team.Members, role)
			}
			for _, child := range children[id] {
				visit(child, id)
			}
		}
		visit(root, "")
		if projectionErr != nil {
			return nil, projectionErr
		}
		for _, room := range metadata.Rooms {
			if roles[room.Lead] == "" {
				continue
			}
			groupCount++
			if groupCount > 2000 {
				return nil, &workspaceops.Problem{Code: "limit_exceeded", Reason: "The team projection exceeds its shared group limit."}
			}
			group := workspaces.TemplateGroup{ID: a.preparationItemID("group", record.ID+"\x00"+root+"\x00"+room.Name), Title: room.Title, Members: []string{}}
			for _, member := range room.Members {
				if member.Kind == "human" {
					continue
				}
				if role := roles[member.Key]; role != "" {
					group.Members = append(group.Members, role)
				} else {
					candidate.Findings = append(candidate.Findings, templateprep.TemplateInventoryFinding{Code: "unresolved_group_member", Reason: "A team group contains a role outside the selected tree."})
				}
			}
			sort.Strings(group.Members)
			if room.Budget != bus.NoTurnBudget {
				budget := room.Budget
				group.TurnBudget = &budget
			}
			candidate.Team.Groups = append(candidate.Team.Groups, group)
		}
		result = append(result, candidate)
	}
	return result, nil
}

func (a *App) preparationRoleSettings(busID string) (string, string, map[string]string, bool) {
	chat := ""
	for id, binding := range a.settings.BusSessions {
		if binding == busID {
			if chat != "" {
				return "", "", nil, false
			}
			chat = id
		}
	}
	provider := a.settings.SessionProviders[chat]
	if chat == "" || provider == "" {
		return "", "", nil, false
	}
	model, _ := savedModelChoice(a.settings, provider, chat)
	options := map[string]string{}
	for _, option := range savedCatalog(a.settings, provider) {
		if strings.EqualFold(option.ID, "mode") || strings.EqualFold(option.Category, "mode") || strings.EqualFold(option.Category, "model") {
			continue
		}
		key := strings.ToLower(option.ID)
		if strings.Contains(key, "token") || strings.Contains(key, "password") || strings.Contains(key, "secret") || strings.Contains(key, "credential") || strings.Contains(key, "cookie") || strings.Contains(key, "apikey") || strings.Contains(key, "instruction") || strings.Contains(key, "prompt") {
			continue
		}
		var value string
		if raw, ok := a.settings.SessionOptions[chat][option.ID]; ok && json.Unmarshal(raw, &value) == nil && !filepath.IsAbs(value) && !strings.HasPrefix(value, `\\`) {
			options[option.ID] = value
		}
	}
	return provider, model, options, true
}
