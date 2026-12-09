package templateprep

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"

	"studio/internal/workspaces"
)

// PreviousItems is what an inventory keeps of the starter revision it
// replaces: each item's ID and the facts its matching rules use, never a
// file body. The rules are in the wizard host contract, under Item IDs Kept
// From a Previous Revision.
type PreviousItems struct {
	Files   map[string]string `json:"files"`
	Sources []PreviousSource  `json:"sources"`
	Lead    string            `json:"lead"`
	Members []PreviousRole    `json:"members"`
	Groups  []PreviousGroup   `json:"groups"`
}

type PreviousSource struct{ ID, Kind, Name, Locator string }
type PreviousRole struct{ ID, Title, Lead string }
type PreviousGroup struct{ ID, Title string }

// readPrevious reads the previous package with the shared decoder and keeps
// its item IDs. A package for another starter is refused: the starter's ID is
// the one identity both revisions share.
func readPrevious(templateID string, data []byte) (*PreviousItems, error) {
	pkg, err := workspaces.ReadTemplate(data)
	if err != nil {
		return nil, problem("previous_package_invalid", "The previous package is not a valid template package.")
	}
	t := pkg.Template
	if t.ID != templateID {
		return nil, problem("previous_package_mismatch", "The previous package is a revision of a different starter.")
	}
	p := &PreviousItems{Files: map[string]string{}, Sources: []PreviousSource{}, Members: []PreviousRole{}, Groups: []PreviousGroup{}}
	if t.Folder != nil {
		for _, f := range t.Folder.Files {
			p.Files[f.Path] = f.ID
		}
	}
	for _, s := range t.Sources {
		p.Sources = append(p.Sources, PreviousSource{ID: s.ID, Kind: s.Kind, Name: matchText(s.Name), Locator: canonicalLocator(s.Locator)})
	}
	if t.Team != nil {
		p.Lead = t.Team.Lead.ID
		for _, m := range t.Team.Members {
			p.Members = append(p.Members, PreviousRole{ID: m.ID, Title: matchText(m.Title), Lead: m.Lead})
		}
		for _, g := range t.Team.Groups {
			p.Groups = append(p.Groups, PreviousGroup{ID: g.ID, Title: matchText(g.Title)})
		}
	}
	return p, nil
}

func matchText(s string) string { return strings.TrimSpace(s) }

// canonicalLocator writes a locator with sorted keys and compact values, so
// two locators that say the same thing compare equal.
func canonicalLocator(locator map[string]json.RawMessage) string {
	keys := make([]string, 0, len(locator))
	for k := range locator {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b bytes.Buffer
	for _, k := range keys {
		name, _ := json.Marshal(k)
		b.Write(name)
		b.WriteByte(':')
		if err := json.Compact(&b, locator[k]); err != nil {
			b.Write(locator[k])
		}
		b.WriteByte(',')
	}
	return b.String()
}

// fileID is the previous ID of the stock file at path, when there is one.
func (p *PreviousItems) fileID(path string, directory bool) (string, bool) {
	if p == nil || directory {
		return "", false
	}
	id, ok := p.Files[path]
	return id, ok
}

// pairUnique matches each new item to a previous one sharing its key, when
// exactly one unclaimed item on each side has that key.
func pairUnique(newKeys, oldKeys []string, newDone, oldDone []bool, match func(n, o int)) {
	newBy, oldBy := map[string][]int{}, map[string][]int{}
	for n, k := range newKeys {
		if !newDone[n] {
			newBy[k] = append(newBy[k], n)
		}
	}
	for o, k := range oldKeys {
		if !oldDone[o] {
			oldBy[k] = append(oldBy[k], o)
		}
	}
	for n, k := range newKeys {
		if !newDone[n] && len(newBy[k]) == 1 && len(oldBy[k]) == 1 {
			match(n, oldBy[k][0])
		}
	}
}

// sameID matches an item whose own ID already equals a previous ID. Within
// one run of the program the host gives a source, role or group the same ID
// each time, and that identity outranks a match by name or title.
func sameID(newCount, oldCount int, newID, oldID func(int) string, newDone, oldDone []bool, match func(n, o int)) {
	old := map[string]int{}
	for o := range oldCount {
		old[oldID(o)] = o
	}
	for n := range newCount {
		if o, ok := old[newID(n)]; ok && !newDone[n] && !oldDone[o] {
			match(n, o)
		}
	}
}

// sources gives each source the previous ID it matches: first by kind and
// locator, then by kind and name.
func (p *PreviousItems) sources(rows []TemplateInventorySource) {
	if p == nil {
		return
	}
	newDone, oldDone := make([]bool, len(rows)), make([]bool, len(p.Sources))
	match := func(n, o int) { rows[n].Source.ID = p.Sources[o].ID; newDone[n], oldDone[o] = true, true }
	sameID(len(rows), len(p.Sources), func(n int) string { return rows[n].Source.ID }, func(o int) string { return p.Sources[o].ID }, newDone, oldDone, match)
	for _, key := range []func(kind, name, locator string) string{
		func(kind, _, locator string) string { return kind + "\x00" + locator },
		func(kind, name, _ string) string { return kind + "\x00" + name },
	} {
		newKeys, oldKeys := make([]string, len(rows)), make([]string, len(p.Sources))
		for n, r := range rows {
			newKeys[n] = key(r.Source.Kind, matchText(r.Source.Name), canonicalLocator(r.Source.Locator))
		}
		for o, s := range p.Sources {
			oldKeys[o] = key(s.Kind, s.Name, s.Locator)
		}
		pairUnique(newKeys, oldKeys, newDone, oldDone, match)
	}
}

// team returns a copy of team whose lead, members and groups take the
// previous IDs they match, with every reference to a role rewritten.
func (p *PreviousItems) team(team workspaces.TemplateTeam) workspaces.TemplateTeam {
	if p == nil || p.Lead == "" {
		return team
	}
	ids := map[string]string{team.Lead.ID: p.Lead}
	members := team.Members
	newDone, oldDone := make([]bool, len(members)), make([]bool, len(p.Members))
	matched := false
	match := func(n, o int) {
		ids[members[n].ID] = p.Members[o].ID
		newDone[n], oldDone[o] = true, true
		matched = true
	}
	// previousLead is the previous ID a new member's lead matched, or "".
	previousLead := func(n int) string { return ids[members[n].Lead] }
	byTitleUnderLead := func() {
		newKeys, oldKeys := make([]string, len(members)), make([]string, len(p.Members))
		for n, m := range members {
			if lead := previousLead(n); lead != "" {
				newKeys[n] = lead + "\x00" + matchText(m.Title)
			} else {
				newKeys[n] = "\x01" + m.ID
			}
		}
		for o, m := range p.Members {
			oldKeys[o] = m.Lead + "\x00" + m.Title
		}
		pairUnique(newKeys, oldKeys, newDone, oldDone, match)
	}
	byUniqueTitle := func() {
		count := map[string]int{}
		for _, m := range members {
			count["n"+matchText(m.Title)]++
		}
		for _, m := range p.Members {
			count["o"+m.Title]++
		}
		newKeys, oldKeys := make([]string, len(members)), make([]string, len(p.Members))
		for n, m := range members {
			newKeys[n] = "\x01" + m.ID
			if t := matchText(m.Title); count["n"+t] == 1 && count["o"+t] == 1 {
				newKeys[n] = t
			}
		}
		for o, m := range p.Members {
			oldKeys[o] = "\x02" + m.ID
			if count["n"+m.Title] == 1 && count["o"+m.Title] == 1 {
				oldKeys[o] = m.Title
			}
		}
		pairUnique(newKeys, oldKeys, newDone, oldDone, match)
	}
	renamedInPlace := func() {
		newKeys, oldKeys := make([]string, len(members)), make([]string, len(p.Members))
		for n, m := range members {
			newKeys[n] = "\x01" + m.ID
			if lead := previousLead(n); lead != "" {
				newKeys[n] = lead
			}
		}
		for o, m := range p.Members {
			oldKeys[o] = m.Lead
		}
		pairUnique(newKeys, oldKeys, newDone, oldDone, match)
	}
	sameID(len(members), len(p.Members), func(n int) string { return members[n].ID }, func(o int) string { return p.Members[o].ID }, newDone, oldDone, match)
	for {
		matched = false
		if byTitleUnderLead(); matched {
			continue
		}
		if byUniqueTitle(); matched {
			continue
		}
		if renamedInPlace(); matched {
			continue
		}
		break
	}
	out := team
	out.Lead.ID = rename(ids, team.Lead.ID)
	out.Members = make([]workspaces.TemplateRole, len(members))
	for n, m := range members {
		m.ID, m.Lead = rename(ids, m.ID), rename(ids, m.Lead)
		out.Members[n] = m
	}
	groupDone, oldGroupDone := make([]bool, len(team.Groups)), make([]bool, len(p.Groups))
	groupIDs := map[int]string{}
	newTitles, oldTitles := make([]string, len(team.Groups)), make([]string, len(p.Groups))
	for n, g := range team.Groups {
		newTitles[n] = matchText(g.Title)
	}
	for o, g := range p.Groups {
		oldTitles[o] = g.Title
	}
	groupMatch := func(n, o int) { groupIDs[n] = p.Groups[o].ID; groupDone[n], oldGroupDone[o] = true, true }
	sameID(len(team.Groups), len(p.Groups), func(n int) string { return team.Groups[n].ID }, func(o int) string { return p.Groups[o].ID }, groupDone, oldGroupDone, groupMatch)
	pairUnique(newTitles, oldTitles, groupDone, oldGroupDone, groupMatch)
	out.Groups = make([]workspaces.TemplateGroup, len(team.Groups))
	for n, g := range team.Groups {
		if id, ok := groupIDs[n]; ok {
			g.ID = id
		}
		roles := make([]string, len(g.Members))
		for i, r := range g.Members {
			roles[i] = rename(ids, r)
		}
		g.Members = roles
		out.Groups[n] = g
	}
	out.Budgets = make([]json.RawMessage, len(team.Budgets))
	for n, raw := range team.Budgets {
		out.Budgets[n] = renameBudgetLead(ids, raw)
	}
	if team.Budgets == nil {
		out.Budgets = nil
	}
	return out
}

func rename(ids map[string]string, id string) string {
	if to, ok := ids[id]; ok {
		return to
	}
	return id
}

// renameBudgetLead rewrites an allowance set's lead role ID and keeps the
// rest of the object as it was.
func renameBudgetLead(ids map[string]string, raw json.RawMessage) json.RawMessage {
	var set map[string]json.RawMessage
	var lead string
	if json.Unmarshal(raw, &set) != nil || json.Unmarshal(set["lead"], &lead) != nil {
		return raw
	}
	to, ok := ids[lead]
	if !ok || to == lead {
		return raw
	}
	set["lead"], _ = json.Marshal(to)
	out, err := json.Marshal(set)
	if err != nil {
		return raw
	}
	return out
}
