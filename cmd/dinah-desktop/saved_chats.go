package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"studio/internal/acp"
	"studio/internal/agents"
	"studio/internal/bus"
	"studio/internal/providers"
	"studio/internal/sessionhost"
	"studio/internal/workspaces"
)

type SavedChatInfo struct {
	SessionInfo
	ChatID            string `json:"chatId"`
	Resolution        string `json:"resolution"`
	Reason            string `json:"reason"`
	ObservationSource string `json:"observationSource,omitempty"`
	ObservedAt        string `json:"observedAt,omitempty"`
	Freshness         string `json:"freshness,omitempty"`
}

type SavedChatInventory struct {
	After      string          `json:"after,omitempty"`
	HasMore    bool            `json:"hasMore,omitempty"`
	Generation string          `json:"generation"`
	Chats      []SavedChatInfo `json:"chats"`
	// identity is local query validation, separate from display freshness.
	identity      string
	settingsStamp string
	headers       map[string]*sessionhost.TranscriptHead
}

// SavedChats observes local ownership and already-present runtimes. Native
// history discovery remains in the explicit session-list entry points.
func (a *App) SavedChats() (SavedChatInventory, error) {
	if a.foundation != nil {
		return a.foundationSavedChats()
	}
	return a.savedChatsReadAgain(nil)
}

// errSavedChatsChanged is the refusal of a read during which a chat opened,
// was renamed or otherwise changed, so that the rows could mix two states.
var errSavedChatsChanged = errors.New("Saved chat identities changed while the list was read. Refresh the list.")

// savedChatsReads is how many times a list is read before the person is told
// that it keeps changing.
const savedChatsReads = 3

// savedChatsReadAgain reads the list again when it changed during the read.
// The window reads the list while its chats are still opening after a start,
// and one read then often meets a change; the person was shown the refusal
// as an error although the next read succeeds. Each read is still refused
// whole when it meets a change, and the last refusal is returned.
func (a *App) savedChatsReadAgain(afterSnapshot func(read int)) (SavedChatInventory, error) {
	var view SavedChatInventory
	var err error
	for read := 0; read < savedChatsReads; read++ {
		var hook func()
		if afterSnapshot != nil {
			hook = func() { afterSnapshot(read) }
		}
		view, err = a.savedChatsAtBoundary(hook)
		if !errors.Is(err, errSavedChatsChanged) {
			break
		}
	}
	return view, err
}

// The private boundary lets receiving schedule a real publisher after the
// snapshot, without a timer delay or a retry in the production query.
func (a *App) savedChatsAtBoundary(afterSnapshot func()) (SavedChatInventory, error) {
	return a.savedChatsWithStages(afterSnapshot, false)
}

// savedChatsWithStages can also give the earlier stages of a chat as rows of
// their own, which no list shows (continuedConversations). Removing a chat by
// its identity asks for them, because a stage that still has its own queue on
// the bus is removed by itself when its messages cannot be routed.
func (a *App) savedChatsWithStages(afterSnapshot func(), stages bool) (SavedChatInventory, error) {
	view := SavedChatInventory{Chats: []SavedChatInfo{}}
	if err := a.captureRuntimeInventory(); err != nil {
		return view, err
	}
	a.mu.Lock()
	if a.startupErr != nil {
		err := a.startupErr
		a.mu.Unlock()
		return view, err
	}
	stamp := savedChatsSettingsStamp(a.settings)
	saved, err := a.settings.clone()
	if err == nil {
		saved.logicalMembership = a.membershipForSnapshotLocked()
	}
	runtimes := map[string]SessionInfo{}
	if err == nil {
		for _, chat := range a.runtime.ConversationsLocked() {
			runtimes[chat.ID()] = chat.InfoVersioned()
		}
	}
	a.mu.Unlock()
	if err != nil {
		return view, err
	}
	if afterSnapshot != nil {
		afterSnapshot()
	}
	busTitles, err := a.inventoryBusTitles(saved)
	if err != nil {
		return view, err
	}
	_, headers := sessionhost.ConversationLinks(configDir())
	headerStamp := orgChartTranscriptStamp(headers)
	saved.logicalEvidence = map[string]sessionhost.TranscriptHead{}
	for id, header := range headers {
		saved.logicalEvidence[id] = *header
	}
	for id, info := range runtimes {
		if _, exists := saved.logicalEvidence[id]; !exists {
			saved.logicalEvidence[id] = sessionhost.TranscriptHead{SessionID: id, Provider: info.Provider, Workspace: info.Cwd}
		}
	}
	hidden := map[string]bool{}
	for _, id := range saved.Hidden {
		hidden[id] = true
	}
	continued := continuedConversations(headers, saved)
	notListed := hiddenChats(headers, saved)
	seen := map[string]bool{}
	for _, reference := range logicalChatReferencesFromSettings(saved) {
		members, resolveErr := logicalChatMembersFromSettings(saved, reference)
		metadata, metadataErr := logicalChatMetadataFromSettings(saved, reference)
		if resolveErr == nil {
			resolveErr = metadataErr
		}
		if metadata.Lifecycle != "" && metadata.Lifecycle != "active" {
			continue
		}
		// Removing a chat by its identity reaches a hidden chat too: it is in
		// no list, and removal is the only thing left to do with it.
		excluded := (!stages && (notListed(reference) || notListed(members.Head))) || sessionhost.NotChat(reference) || sessionhost.NotChat(members.Head)
		if _, reserved := saved.RemovedChats[reference]; reserved {
			excluded = true
		}
		for _, member := range members.Members {
			if _, reserved := saved.RemovedChats[member.SessionID]; reserved {
				excluded = true
			}
		}
		// A saved conversation is marked deleted only when the person deleted
		// the chat, so what other records an older build left of it is not a
		// chat in a list.
		deleted := false
		if header := headers[members.Head]; header != nil && header.Deleted {
			deleted = true
		}
		if excluded || ((continued[members.Head] || deleted) && !stages) {
			continue
		}
		id := members.ChatID
		if id == "" {
			id = reference
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		row := SavedChatInfo{SessionInfo: SessionInfo{ID: members.Head, Title: metadata.Title, Cwd: metadata.Workspace}, ChatID: id, Resolution: "resolved"}
		cached, recorded := saved.ListedChats[members.Head]
		if recorded {
			row.UpdatedAt, row.Provider = cached.UpdatedAt, cached.Provider
			row.ObservationSource, row.ObservedAt, row.Freshness = "providerListing", cached.ObservedAt, cached.Freshness
			if row.Freshness == "" {
				row.Freshness = "lastKnown"
			}
		}
		if info, present := runtimes[members.Head]; present {
			row.SessionInfo = info
			row.Title = inventoryTitle(saved, members.Head, info.Title, busTitles[members.Head].Title)
			row.ObservationSource, row.Freshness = "runtime", "current"
		} else {
			if header, local := saved.logicalEvidence[members.Head]; local && !header.Deleted {
				row.State = &ChatState{Life: lifeClosed}
			}
			providerTitle := cached.Title
			if providerTitle == "" {
				providerTitle = cached.LocalTitle
			}
			row.Title = inventoryTitle(saved, members.Head, providerTitle, busTitles[members.Head].Title)
			if provider := saved.SessionProviders[members.Head]; provider != "" {
				row.Provider = provider
			}
			if row.Provider == "" {
				row.Provider = saved.logicalEvidence[members.Head].Provider
			}
			row.Model = savedModelName(saved, row.Provider, members.Head)
		}
		if busTitles[members.Head].Retired {
			row.State = &ChatState{Life: lifeRetired}
		}
		if resolveErr != nil {
			row.ID, row.Resolution, row.Reason = id, "repair", resolveErr.Error()
			if title := saved.SessionTitles[reference]; title != "" {
				row.Title = title
			}
			if evidence := saved.logicalEvidence[reference]; evidence.Workspace != "" && evidence.Provider != "" {
				row.Cwd, row.Provider = evidence.Workspace, evidence.Provider
			}
		}
		if row.Resolution == "resolved" && (row.Cwd == "" || row.Provider == "") {
			row.ID, row.Resolution = id, "repair"
			row.Reason = "This saved chat is missing workspace or program metadata."
		}
		for _, member := range members.Members {
			provider := member.Provider
			if provider == "" {
				provider = saved.logicalEvidence[member.SessionID].Provider
			}
			at := a.journals.Latest(member.SessionID, func(id string) string {
				return sessionhost.JournalPath(configDir(), id, providers.For(provider).JournalFolder)
			})
			if !at.IsZero() {
				row.UpdatedAt = sessionhost.LatestActivity(row.UpdatedAt, at.UTC().Format(time.RFC3339Nano))
			}
		}
		view.Chats = append(view.Chats, row)
	}
	sort.Slice(view.Chats, func(i, j int) bool {
		left, _ := time.Parse(time.RFC3339Nano, view.Chats[i].UpdatedAt)
		right, _ := time.Parse(time.RFC3339Nano, view.Chats[j].UpdatedAt)
		if !left.Equal(right) {
			return left.After(right)
		}
		return view.Chats[i].ChatID < view.Chats[j].ChatID
	})
	a.mu.Lock()
	current := savedChatsSettingsStamp(a.settings)
	currentRuntimes := map[string]SessionInfo{}
	for _, chat := range a.runtime.ConversationsLocked() {
		currentRuntimes[chat.ID()] = chat.InfoVersioned()
	}
	a.mu.Unlock()
	currentBusTitles, err := a.inventoryBusTitles(saved)
	if err != nil {
		return SavedChatInventory{}, err
	}
	_, currentHeaders := sessionhost.ConversationLinks(configDir())
	if current != stamp || orgChartTranscriptStamp(currentHeaders) != headerStamp || inventoryRuntimeIdentity(runtimes) != inventoryRuntimeIdentity(currentRuntimes) || inventoryHash(busTitles) != inventoryHash(currentBusTitles) {
		return SavedChatInventory{}, errSavedChatsChanged
	}
	stable := append([]SavedChatInfo(nil), view.Chats...)
	for i := range stable {
		stable[i].StateGen, stable[i].StateVer = "", 0
	}
	data, err := json.Marshal([]any{stamp, headerStamp, busTitles, stable})
	if err != nil {
		return SavedChatInventory{}, err
	}
	view.Generation = fmt.Sprintf("%x", sha256.Sum256(data))
	view.identity = inventoryHash([]any{stamp, headerStamp, busTitles, inventoryRuntimeIdentity(runtimes)})
	view.settingsStamp, view.headers = stamp, headers
	return view, nil
}

// savedModelName is the name of the model a chat that is not open gets back
// when it opens: the value saved for it, after a substitution stored for that
// value (option_substitutions.go), named as the program's last list of
// options names it. It is "" when the program offers no choice of model,
// nothing is saved for the chat, or the list gives the value no name.
func savedModelName(saved Settings, provider, session string) string {
	_, name := savedModelChoice(saved, provider, session)
	return name
}

// savedModelChoice is the model value a chat that is not open gets back when
// it opens, as savedModelName finds it, with its name. The value is "" when
// nothing is saved for the chat or the program offers no choice of model.
func savedModelChoice(saved Settings, provider, session string) (value, name string) {
	provider = normalizedProvider(provider)
	catalog := savedCatalog(saved, provider)
	option, ok := agents.ModelOption(catalog)
	if !ok {
		return "", ""
	}
	raw, ok := saved.SessionOptions[session][option.ID]
	if !ok {
		return "", ""
	}
	for _, sub := range saved.OptionSubstitutions[provider] {
		if sub.Option == option.ID && sameValue(sub.From, raw) {
			raw = sub.To
			break
		}
	}
	return judgeOptionString(raw), agents.ModelValueName(catalog, raw)
}

// savedCatalog is the program's last list of options, which describes the
// settings of its chats that are not open.
func savedCatalog(saved Settings, provider string) []acp.ConfigOption {
	if providers.For(normalizedProvider(provider)).OwnPreferences {
		return saved.ProviderCatalogs[provider]
	}
	return saved.Catalog
}

// continuedConversations are the saved conversations that another saved
// conversation continues: the earlier stages of a chat that was switched to
// another program, compacted, or moved to another workspace. Such a stage can
// no longer be worked in, and opening it opens the chat's newest stage
// (SessionLifecycle.current), so it is part of that chat and never a chat of
// its own in a list. The stage stays out of the lists when the newer stage
// was deleted, because the person deleted that chat. It stays in them when
// the only newer session is the target of a switch that did not finish
// (sessionhost.UnfinishedTargets), which opening the chat passes over by the
// same rule (Continuations.Resolve): a chat is listed as the session it opens
// as.
func continuedConversations(headers map[string]*sessionhost.TranscriptHead, saved Settings) map[string]bool {
	unfinished := unfinishedTargets(headers, saved)
	continued := map[string]bool{}
	for id, header := range headers {
		if header == nil || header.ParentSessionID == "" || header.ParentSessionID == id || unfinished[id] {
			continue
		}
		continued[header.ParentSessionID] = true
	}
	return continued
}

func unfinishedTargets(headers map[string]*sessionhost.TranscriptHead, saved Settings) map[string]bool {
	hidden := map[string]bool{}
	for _, id := range saved.Hidden {
		hidden[id] = true
	}
	return sessionhost.UnfinishedTargets(headers, func(id string) bool { return hidden[id] })
}

// hiddenChats says which sessions the hidden list keeps out of the lists. A
// hidden session that continues a listed stage of its chat is that chat's
// newest stage and is listed: the mark was left on it by the switch that made
// it, in a build that did not take the mark off, and the chat was worked in
// there afterwards. Everything else on the hidden list stays out: a session
// that continues nothing, the target of a switch that did not finish, and a
// session whose older stages are all hidden, removed or gone as well.
func hiddenChats(headers map[string]*sessionhost.TranscriptHead, saved Settings) func(string) bool {
	hidden := map[string]bool{}
	for _, id := range saved.Hidden {
		hidden[id] = true
	}
	unfinished := sessionhost.UnfinishedTargets(headers, func(id string) bool { return hidden[id] })
	return func(id string) bool {
		seen := map[string]bool{}
		for hidden[id] && !seen[id] {
			seen[id] = true
			header := headers[id]
			if header == nil || header.Deleted || unfinished[id] || header.ParentSessionID == "" || header.ParentSessionID == id {
				return true
			}
			parent := headers[header.ParentSessionID]
			if parent == nil || parent.Deleted {
				return true
			}
			if _, removed := saved.RemovedChats[header.ParentSessionID]; removed {
				return true
			}
			id = header.ParentSessionID
		}
		return hidden[id]
	}
}

func savedChatsSettingsStamp(saved Settings) string {
	// Settings unrelated to chat ownership must not invalidate an observation.
	// Listing timestamps describe freshness; identity and repair metadata remain
	// guarded. The returned rows still carry the captured freshness and state.
	listed := map[string]listedChat{}
	for id, row := range saved.ListedChats {
		row.UpdatedAt, row.ObservedAt, row.Freshness, row.Sequence = "", "", "", 0
		listed[id] = row
	}
	spaces := make([][3]string, 0, len(saved.WorkspaceRecords))
	for _, row := range saved.WorkspaceRecords {
		spaces = append(spaces, [3]string{row.ID, row.Name, workspaces.ExecutionPath(row)})
	}
	data, _ := json.Marshal([]any{listed, saved.SessionProviders, saved.SessionTitles,
		saved.JudgedTitles, saved.BusSessions, saved.ChatBindings, saved.ChatTransfers,
		saved.ChatTransferHistory, saved.RemovedChats, saved.Hidden, spaces})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func inventoryRuntimeIdentity(rows map[string]SessionInfo) string {
	identities := map[string][4]string{}
	for id, row := range rows {
		identities[id] = [4]string{row.ID, row.Provider, row.Cwd, row.Title}
	}
	return inventoryHash(identities)
}

func inventoryHash(value any) string {
	data, _ := json.Marshal(value)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func inventoryRuntimeHash(rows map[string]SessionInfo) string {
	stable := map[string]SessionInfo{}
	for id, row := range rows {
		// The numbers that order snapshots are not part of a chat's state.
		row.StateGen, row.StateVer, row.StateEpoch = "", 0, ""
		stable[id] = row
	}
	return inventoryHash(stable)
}

type inventoryBusMetadata struct {
	Title   string
	Retired bool
}

func (a *App) inventoryBusTitles(saved Settings) (map[string]inventoryBusMetadata, error) {
	titles := map[string]inventoryBusMetadata{}
	if len(saved.BusSessions) == 0 {
		return titles, nil
	}
	err := a.busHost().With(func(b *bus.Bus) error {
		ids := make([]string, 0, len(saved.BusSessions))
		for _, recipient := range saved.BusSessions {
			if recipient != "" {
				ids = append(ids, recipient)
			}
		}
		rows, err := b.SessionInventory(context.Background(), ids)
		if err != nil {
			return err
		}
		for id, recipient := range saved.BusSessions {
			if row, ok := rows[recipient]; ok {
				titles[id] = inventoryBusMetadata{Title: row.Title, Retired: row.Retired}
			}
		}
		return nil
	})
	return titles, err
}

// savedChatIdentity validates the same ownership inputs as SavedChats without
// rebuilding display rows, model names, activity timestamps or their JSON.
func (a *App) savedChatIdentity() (string, error) {
	if a.foundation != nil {
		a.mu.Lock()
		saved, err := a.metadataSettingsLocked()
		a.mu.Unlock()
		if err != nil {
			return "", err
		}
		return foundationSnapshotIdentity(saved), nil
	}
	if err := a.captureRuntimeInventory(); err != nil {
		return "", err
	}
	a.mu.Lock()
	stamp := savedChatsSettingsStamp(a.settings)
	saved, err := a.settings.clone()
	runtimes := map[string]SessionInfo{}
	for _, chat := range a.runtime.ConversationsLocked() {
		runtimes[chat.ID()] = chat.InfoVersioned()
	}
	a.mu.Unlock()
	if err != nil {
		return "", err
	}
	busTitles, err := a.inventoryBusTitles(saved)
	if err != nil {
		return "", err
	}
	_, headers := sessionhost.ConversationLinks(configDir())
	headerStamp := orgChartTranscriptStamp(headers)
	a.mu.Lock()
	current := savedChatsSettingsStamp(a.settings)
	currentRuntimes := map[string]SessionInfo{}
	for _, chat := range a.runtime.ConversationsLocked() {
		currentRuntimes[chat.ID()] = chat.InfoVersioned()
	}
	a.mu.Unlock()
	currentBusTitles, err := a.inventoryBusTitles(saved)
	if err != nil {
		return "", err
	}
	_, currentHeaders := sessionhost.ConversationLinks(configDir())
	if current != stamp || orgChartTranscriptStamp(currentHeaders) != headerStamp || inventoryRuntimeIdentity(runtimes) != inventoryRuntimeIdentity(currentRuntimes) || inventoryHash(busTitles) != inventoryHash(currentBusTitles) {
		return "", errSavedChatsChanged
	}
	return inventoryHash([]any{stamp, headerStamp, busTitles, inventoryRuntimeIdentity(runtimes)}), nil
}
