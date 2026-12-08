package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"

	"studio/internal/agents"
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
	for _, row := range metadata.RoleRemits {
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
		candidate := templateprep.TeamCandidate{Key: root, Title: sessions[root].Title, SettingsFrom: map[string]string{}}
		roles := map[string]string{}
		settled := map[string]templateprep.RoleSettings{}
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
				candidate.Findings = append(candidate.Findings, templateprep.TemplateInventoryFinding{ItemID: portable, Title: strings.TrimSpace(sessions[id].Title), Code: code, Reason: reason})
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
			if strings.TrimSpace(role.Title) == "" {
				finding("missing_stored_title", "A team role has no stored title and cannot be selected.")
			}
			if strings.TrimSpace(role.Remit) == "" {
				finding("missing_stored_remit", "Team \""+candidate.Title+"\" has a role without a stored remit and cannot be selected.")
			}
			provider, model, options, resolved := a.preparationRoleSettings(id)
			if resolved {
				candidate.SettingsFrom[portable] = templateprep.SettingsFromChat
			} else {
				// A product may supply a role's settings that the window could
				// not resolve, given its lead's when they were resolved.
				query := templateprep.RoleSettingsQuery{RoleID: portable, Title: row.Title}
				if lead, ok := settled[parent]; ok {
					query.Lead = &lead
				}
				if supplied, ok := templateprep.UnresolvedRoleSettings(query); ok && supplied.Provider != "" {
					provider, model, options, resolved = supplied.Provider, supplied.Model, supplied.Options, true
					candidate.SettingsFrom[portable] = templateprep.SettingsFromSource
				}
			}
			if resolved {
				settled[id] = templateprep.RoleSettings{Provider: provider, Model: model, Options: options}
			}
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
		sets := map[string][]workspaces.TemplateAllowance{}
		for _, allowance := range metadata.Allowances {
			if lead := roles[allowance.Lead]; lead != "" {
				sets[lead] = append(sets[lead], workspaces.TemplateAllowance{Provider: allowance.Provider, Allowance: allowance.Allowance})
			}
		}
		leads := make([]string, 0, len(sets))
		for lead := range sets {
			leads = append(leads, lead)
		}
		sort.Strings(leads)
		for _, lead := range leads {
			set := workspaces.TemplateAllowanceSet{Lead: lead, Allowances: sets[lead]}
			sort.Slice(set.Allowances, func(i, j int) bool { return set.Allowances[i].Provider < set.Allowances[j].Provider })
			raw, _ := json.Marshal(set)
			if _, err := workspaces.ReadTemplateAllowanceSet(raw); err != nil {
				candidate.Findings = append(candidate.Findings, templateprep.TemplateInventoryFinding{ItemID: lead, Code: "invalid_team_allowance", Reason: "A stored allowance cannot be represented by the template contract."})
				continue
			}
			if len(raw) > (16<<20)-projectionBytes {
				return nil, &workspaceops.Problem{Code: "limit_exceeded", Reason: "The team projection exceeds its shared metadata byte limit."}
			}
			projectionBytes += len(raw)
			candidate.Team.Budgets = append(candidate.Team.Budgets, raw)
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
			raw, _ := json.Marshal(group)
			if len(raw) > (16<<20)-projectionBytes {
				return nil, &workspaceops.Problem{Code: "limit_exceeded", Reason: "The team projection exceeds its shared metadata byte limit."}
			}
			projectionBytes += len(raw)
			candidate.Team.Groups = append(candidate.Team.Groups, group)
		}
		result = append(result, candidate)
	}
	return result, nil
}

func (a *App) preparationRoleSettings(busID string) (string, string, map[string]string, bool) {
	chat := ""
	if a.foundation != nil {
		// The role's chat is the live record its bus identity names. After a
		// program switch or workspace continuation that record has an ID of
		// its own, and the earlier records stay as hidden history.
		if head, err := a.foundation.RecipientHead(context.Background(), busID); err == nil {
			chat = head
		}
	}
	bindings := map[string]string{}
	if a.foundation == nil {
		bindings = a.settings.BusSessions
	}
	for id, binding := range bindings {
		if binding == busID {
			if chat != "" {
				return "", "", nil, false
			}
			chat = id
		}
	}
	if chat == "" {
		return "", "", nil, false
	}
	provider := a.chatProviderLocked(chat)
	saved := a.settings
	if a.foundation != nil {
		saved.SessionOptions = map[string]map[string]json.RawMessage{chat: a.chatOptionsLocked(chat)}
	}
	model, _ := savedModelChoice(saved, provider, chat)
	catalog := savedCatalog(a.settings, provider)
	values := a.chatOptionsLocked(chat)
	if live := a.runtime.ConversationLocked(chat); live != nil {
		provider = normalizedProvider(live.Provider())
		catalog = live.Options()
		values = map[string]json.RawMessage{}
		model = ""
		if option, ok := agents.ModelOption(catalog); ok {
			model = judgeOptionString(option.CurrentValue)
		}
		for _, option := range catalog {
			values[option.ID] = option.CurrentValue
		}
	}
	if provider == "" {
		return "", "", nil, false
	}
	// The chat store records the model a closed chat has, whether or not the
	// program's option list was ever saved and whatever that list says, so its
	// record is used when it has one. Older imported records keep the model
	// only among their saved options.
	if a.foundation != nil && a.runtime.ConversationLocked(chat) == nil {
		if _, session, err := a.storedChat(context.Background(), chat); err == nil && session.Model != "" {
			model = session.Model
		} else if raw, ok := values["model"]; ok {
			var value string
			if json.Unmarshal(raw, &value) == nil && value != "" {
				model = value
			}
		}
	}
	options := map[string]string{}
	for _, option := range catalog {
		if strings.EqualFold(option.ID, "mode") || strings.EqualFold(option.Category, "mode") || strings.EqualFold(option.Category, "model") {
			continue
		}
		key := strings.ToLower(option.ID)
		if strings.Contains(key, "token") || strings.Contains(key, "password") || strings.Contains(key, "secret") || strings.Contains(key, "credential") || strings.Contains(key, "cookie") || strings.Contains(key, "apikey") || strings.Contains(key, "instruction") || strings.Contains(key, "prompt") {
			continue
		}
		var value string
		if raw, ok := values[option.ID]; ok && json.Unmarshal(raw, &value) == nil && !filepath.IsAbs(value) && !strings.HasPrefix(value, `\\`) {
			options[option.ID] = value
		}
	}
	return provider, model, options, true
}
