package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"studio/internal/foundation"
	"studio/internal/sessionhost"

	"studio/internal/bus"
	"studio/internal/layout"
)

// These projections are called with a.mu held. Foundation metadata belongs to
// the durable logical chat and its active provider session, never legacy maps.
func (a *App) chatTitleLocked(id string) string {
	if a.foundation != nil {
		c, err := a.foundation.Chat(context.Background(), id)
		if err != nil {
			return ""
		}
		return c.Title
	}
	return a.settings.SessionTitles[id]
}
func (a *App) chatProviderLocked(id string) string {
	if a.foundation != nil {
		c, err := a.foundation.Chat(context.Background(), id)
		if err != nil {
			return ""
		}
		p, err := a.foundation.Session(context.Background(), c.ActiveSessionID)
		if err != nil {
			return ""
		}
		return p.Provider
	}
	return a.settings.SessionProviders[id]
}
func (a *App) chatOptionsLocked(id string) map[string]json.RawMessage {
	if a.foundation != nil {
		c, err := a.foundation.Chat(context.Background(), id)
		if err != nil {
			return nil
		}
		p, err := a.foundation.Session(context.Background(), c.ActiveSessionID)
		if err != nil {
			return nil
		}
		var values map[string]json.RawMessage
		if json.Unmarshal(p.Options, &values) != nil {
			return nil
		}
		return values
	}
	return a.settings.SessionOptions[id]
}
func (a *App) chatRecipientLocked(id string) string {
	if a.foundation == nil {
		return a.settings.BusSessions[id]
	}
	root, current, err := a.foundation.ContinuationIdentity(context.Background(), id)
	if err != nil || current != id {
		return ""
	}
	workspace, err := a.foundation.RecipientWorkspace(context.Background(), root)
	if err != nil {
		return ""
	}
	known := ""
	_, _ = a.busHost().IfOpen(func(b *bus.Bus) error {
		s, err := b.Session(context.Background(), root)
		if err == nil && layout.SamePath(s.WorkspacePath, workspace) {
			known = root
		}
		return err
	})
	return known
}

// The page's versioned session/catalog projections own foundation titles.
// A legacy global title override would bypass those projections.
func (a *App) chatTitlesLocked() map[string]string {
	if a.foundation != nil {
		return nil
	}
	return maps.Clone(a.settings.SessionTitles)
}

func (a *App) chatHiddenCountLocked() int {
	if a.foundation != nil {
		return 0
	}
	return len(a.settings.Hidden)
}

type foundationChatMetadata struct {
	Chat    foundation.Chat
	Session foundation.ProviderSession
}

// metadataSettingsLocked builds a detached projection for one query.
// Empty references request bounded pages of indexed chat metadata.
func (a *App) metadataSettingsLocked(references ...string) (Settings, error) {
	saved, err := a.settings.clone()
	if err != nil || a.foundation == nil {
		return saved, err
	}
	saved.BusSessions = map[string]string{}
	saved.SessionTitles = map[string]string{}
	saved.SessionProviders = map[string]string{}
	saved.SessionOptions = map[string]map[string]json.RawMessage{}
	saved.ListedChats = map[string]listedChat{}
	saved.ListingScopes = nil
	saved.NativeSessions = nil
	saved.NativeRecoveryAttempts = nil
	saved.ChatBindings = nil
	saved.ChatTransfers = nil
	saved.ChatTransferHistory = nil
	saved.RemovedChats = nil
	saved.MovedChats = nil
	saved.Hidden = nil
	saved.JudgedTitles = nil
	saved.ArchivedThreads = nil
	saved.ThreadsToArchive = nil
	saved.logicalEvidence = map[string]sessionhost.TranscriptHead{}
	saved.logicalMembership = nil
	saved.foundationChats = map[string]foundationChatMetadata{}
	add := func(c foundation.Chat) error {
		p, err := a.foundation.Session(context.Background(), c.ActiveSessionID)
		if err != nil {
			return err
		}
		saved.foundationChats[c.ID] = foundationChatMetadata{c, p}
		saved.SessionTitles[c.ID] = c.Title
		saved.SessionProviders[c.ID] = p.Provider
		values := map[string]json.RawMessage{}
		if err = json.Unmarshal(p.Options, &values); err != nil {
			return err
		}
		saved.SessionOptions[c.ID] = values
		saved.ListedChats[c.ID] = listedChat{Provider: p.Provider, Workspace: c.Workspace, Title: c.Title, LocalTitle: c.Title, LocalObservation: true, UpdatedAt: c.UpdatedAt}
		if id := a.chatRecipientLocked(c.ID); id != "" {
			saved.BusSessions[c.ID] = id
		}
		return nil
	}
	if len(references) > 0 {
		for _, id := range references {
			c, err := a.foundation.Chat(context.Background(), id)
			if err != nil {
				return saved, err
			}
			if err = add(c); err != nil {
				return saved, err
			}
		}
	} else {
		q := foundation.DirectoryQuery{}
		for {
			page, err := a.foundation.ReadDirectory(context.Background(), q)
			if err != nil {
				return saved, err
			}
			for _, c := range page.Chats {
				if err = add(c); err != nil {
					return saved, err
				}
			}
			if !page.HasMore {
				break
			}
			q.After = page.After
		}
	}
	return saved, nil
}
func foundationMembership(saved Settings, id string) (LogicalChatMembers, error) {
	m, ok := saved.foundationChats[id]
	if !ok {
		return LogicalChatMembers{}, foundation.ErrInvalid
	}
	digest, _ := json.Marshal([]any{m.Chat.ID, m.Chat.Generation, m.Chat.ActiveSessionID})
	return LogicalChatMembers{ChatID: id, Head: id, Generation: fmt.Sprintf("%x", sha256.Sum256(digest)), Members: []LogicalChatMember{{SessionID: id, Provider: m.Session.Provider, NativeID: m.Session.NativeID, State: "active"}}, UnresolvedAllocations: []LogicalChatAllocation{}, SeparateRecipients: []LogicalChatRelation{}}, nil
}
func foundationSnapshotIdentity(saved Settings) string {
	data, _ := json.Marshal(saved.foundationChats)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func (a *App) foundationChartInventory() (SavedChatInventory, error) {
	a.mu.Lock()
	saved, err := a.metadataSettingsLocked()
	a.mu.Unlock()
	if err != nil {
		return SavedChatInventory{}, err
	}
	out := SavedChatInventory{Chats: []SavedChatInfo{}, identity: foundationSnapshotIdentity(saved), settingsStamp: orgChartOwnershipStamp(saved)}
	for id, m := range saved.foundationChats {
		if !m.Chat.Head {
			continue
		}
		info := SessionInfo{ID: id, Cwd: m.Chat.Workspace, Title: m.Chat.Title, Provider: m.Session.Provider, Model: m.Session.Model, UpdatedAt: m.Chat.UpdatedAt}
		if live := a.session(id); live != nil {
			info = live.InfoVersioned()
		}
		st := a.chatState(context.Background(), nil, saved.BusSessions[id], id, false, false)
		info.State = &st
		out.Chats = append(out.Chats, SavedChatInfo{SessionInfo: info, ChatID: id, Resolution: "resolved", ObservationSource: "foundation", Freshness: "current"})
	}
	out.Generation = out.identity
	return out, nil
}
