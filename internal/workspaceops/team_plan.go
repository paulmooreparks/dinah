package workspaceops

import (
	"slices"
	"strings"

	"studio/internal/workspaces"
)

// orderedRoles puts the team's lead first and every member after its own
// lead, so the chat a member reports to always exists before the member is
// placed. Package validation has already refused unknown leads and cycles.
func orderedRoles(team *workspaces.TemplateTeam) []workspaces.TemplateRole {
	out := []workspaces.TemplateRole{team.Lead}
	placed := map[string]bool{team.Lead.ID: true}
	remaining := team.Members
	for len(remaining) > 0 {
		var next []workspaces.TemplateRole
		for _, role := range remaining {
			if placed[role.Lead] {
				out = append(out, role)
				placed[role.ID] = true
			} else {
				next = append(next, role)
			}
		}
		if len(next) == len(remaining) {
			return append(out, next...)
		}
		remaining = next
	}
	return out
}

// planTeam plans one item for each role, group and allowance. A role's chat
// is made with the chosen program, or the role's own, and the chosen model,
// or the role's own, when the program offers it. The checks are those of docs/design/wizard-host-contract.md
// Table 3 that this build can make.
func planTeam(req PlanRequest, team *workspaces.TemplateTeam, env Environment) []PlannedItem {
	roles := orderedRoles(team)
	selected := map[string]bool{}
	for _, role := range roles {
		selected[role.ID] = !excluded(req, role.ID)
	}
	var items []PlannedItem
	for _, role := range roles {
		program := role.Provider
		if chosen := req.Choices[role.ID].Provider; chosen != "" {
			program = chosen
		}
		i := PlannedItem{ID: role.ID, Kind: "role", Key: role.ID, Action: "allocate", Desired: program, Required: !role.Optional}
		// A role's model is applied once its chat is made, since a program
		// says which models it offers only for a chat; one it does not offer
		// is reported then, by name. Per-role settings are not applied in
		// this build, and each one asked for is listed before the person
		// confirms.
		i.Model = role.Model
		if chosen := req.Choices[role.ID].Model; chosen != "" {
			i.Model = chosen
		}
		if offered, known := env.Models[program]; known && i.Model != "" && !slices.Contains(offered, i.Model) {
			i.NotApplied = append(i.NotApplied, NotApplied{ID: "model", Reason: "The program does not offer model \"" + i.Model + "\", so the chat uses its program's default model."})
		}
		if len(role.Options) > 0 {
			i.NotApplied = append(i.NotApplied, NotApplied{ID: "settings", Reason: "Per-role settings are not applied in this build, so the chat uses its program's defaults."})
		}
		if applied, ok := env.Applied[role.ID]; ok && applied.Kind == "role" && applied.Resource != "" {
			i.Action, i.Classification, i.Expected = "same", "same", applied.Resource
		}
		switch {
		case !selected[role.ID]:
			i.Action = "skip"
		case role.Lead != "" && !selected[role.Lead]:
			i.Code, i.Reason = "unknown_lead", "The role reports to a role that was left out."
		case i.Action == "allocate" && !env.Programs[program]:
			i.Code, i.Reason = "program_unavailable", "This build does not offer the role's program."
		}
		items = append(items, i)
	}
	for _, group := range team.Groups {
		i := PlannedItem{ID: group.ID, Kind: "group", Key: group.ID, Action: "group", Desired: group.Title, Required: true}
		if applied, ok := env.Applied[group.ID]; ok && applied.Kind == "group" && applied.Resource != "" {
			i.Action, i.Classification, i.Expected = "same", "same", applied.Resource
		}
		if excluded(req, group.ID) {
			i.Action = "skip"
		} else {
			for _, member := range group.Members {
				if !selected[member] {
					i.Code, i.Reason = "unknown_member", "A member of the group is a role that was left out."
				}
			}
		}
		items = append(items, i)
	}
	for n := range team.Budgets {
		id := "@budget:" + decimal(n)
		items = append(items, PlannedItem{ID: id, Kind: "budget", Key: id, Action: "skip", Classification: "not-available", Reason: "Team allowances are not applied in this build."})
	}
	return items
}

// planBriefs plans the once-only send of each brief the person asked for.
func planBriefs(req PlanRequest, team *workspaces.TemplateTeam) []PlannedItem {
	var items []PlannedItem
	for _, role := range orderedRoles(team) {
		chosen := req.Choices[role.ID].Brief
		if chosen == nil || !*chosen {
			continue
		}
		i := PlannedItem{ID: "@brief:" + role.ID, Kind: "brief", Key: role.ID, Action: "send", Required: true}
		switch {
		case excluded(req, role.ID):
			i.Code, i.Reason = "unknown_role", "The brief belongs to a role that was left out."
		case strings.TrimSpace(role.Brief) == "":
			i.Code, i.Reason = "empty_brief", "The role has no brief to send."
		}
		items = append(items, i)
	}
	return items
}
