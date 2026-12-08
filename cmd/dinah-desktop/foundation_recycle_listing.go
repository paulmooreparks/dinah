package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sort"
	"time"

	"studio/internal/bus"
	"studio/internal/foundation"
)

// Foundation listing uses local metadata only. It never reads message bodies,
// provider history or legacy transcript archives.
func (a *App) foundationCleanupListing(only string) (ChatCleanupListing, error) {
	ctx := context.Background()
	listing := ChatCleanupListing{Rows: []ChatCleanupRow{}, Removed: []ChatCleanupRow{}, RetentionDays: 30, GeneratedAt: a.cleanupNow().Format(time.RFC3339Nano), ProviderDeletionEnabled: true, FinalDeleteConfirmation: chatCleanupFinalConfirmation}
	a.mu.Lock()
	saved, err := a.settings.clone()
	a.mu.Unlock()
	if err != nil {
		return listing, err
	}
	seen := map[string]bool{}
	add := func(chat foundation.Chat, entry *foundation.RecycleEntry) error {
		if seen[chat.ID] {
			return errCleanupChanged
		}
		seen[chat.ID] = true
		if entry == nil && chat.ActiveSessionID != "" {
			session, e := a.foundation.Session(ctx, chat.ActiveSessionID)
			if e != nil {
				return e
			}
			chat.Provider, chat.Model = session.Provider, session.Model
		}
		if chat.UpdatedAt == time.UnixMicro(0).UTC().Format(time.RFC3339Nano) {
			chat.UpdatedAt = ""
		}
		row := ChatCleanupRow{SessionID: chat.ID, SessionIDs: []string{chat.ID}, Title: chat.Title, Workspace: chat.Workspace, LastActivity: chat.UpdatedAt, Provider: chat.Provider, ProviderName: providerName(chat.Provider), ProgramCopies: []ChatProgramCopy{}, ProviderDeletion: "unknown", FinalDeleteConfirmation: chatCleanupFinalConfirmation}
		if entry == nil || entry.Phase == "retained" {
			token := ""
			if entry != nil {
				token = entry.Token
			}
			empty, e := a.foundation.CleanupHistoryEmpty(ctx, chat.ID, token)
			if e != nil {
				return e
			}
			row.MessageCountKnown = empty
		}
		for _, workspace := range saved.WorkspaceRecords {
			if workspace.ExecutionPath == chat.Workspace {
				row.WorkspaceID, row.WorkspaceName = workspace.ID, workspace.Name
			}
			for _, pin := range workspace.Pins {
				if pin.Kind == "chat" && pin.Session == chat.ID {
					row.Pinned = true
				}
			}
		}
		if row.WorkspaceName == "" {
			row.WorkspaceName = filepath.Base(chat.Workspace)
		}
		if live := a.session(chat.ID); live != nil && entry == nil {
			row.Open, row.Working = true, live.Working() || live.Receiving()
		}
		after := ""
		for {
			var page []foundation.RecycleAttachment
			var e error
			if entry == nil {
				page, e = a.foundation.CleanupAttachments(ctx, chat.ID, after, 32)
			} else {
				page, e = a.foundation.RecycleAttachments(ctx, chat.ID, entry.Token, after, 32)
			}
			if e != nil {
				return e
			}
			for _, member := range page {
				copy := ChatProgramCopy{SessionID: member.SessionID, Provider: member.Provider, ProviderName: providerName(member.Provider), Deletion: "unknown", CopyRemains: true}
				if member.NativeResult != nil {
					copy.Deletion, copy.CopyRemains, copy.Reason = member.NativeResult.Deletion, member.NativeResult.CopyRemains, member.NativeResult.Reason
				}
				if !member.OrderKnown {
					if copy.Reason != "" {
						copy.Reason += " "
					}
					copy.Reason += "The creation order of this older program copy is unknown."
				}
				row.ProgramCopies = append(row.ProgramCopies, copy)
				after = member.SessionID
			}
			if len(page) < 32 {
				break
			}
		}
		if entry == nil {
			_, pending, e := a.foundation.RestoreNotification(ctx, chat.ID)
			if e != nil {
				return e
			}
			if pending {
				row.RuntimeNote = "Restore has published this chat. Display refresh is still pending."
				if _, e = a.foundationRestoreDisplayHook(); e != nil {
					row.RestoreRefusal = e.Error()
				} else {
					row.Restorable = true
				}
				listing.Removed = append(listing.Removed, row)
			} else {
				row.Refusal = a.foundationCleanupBusyRefusal(chat.ID)
				if row.Refusal == "" && chat.Head {
					if root, _, cErr := a.foundation.ContinuationIdentity(ctx, chat.ID); cErr == nil && root != "" {
						if bErr := a.busHost().With(func(b *bus.Bus) error {
							return b.CheckRecipientRemoval(root)
						}); bErr != nil {
							var lead *bus.TeamLeadRefusal
							if errors.As(bErr, &lead) {
								row.Refusal = lead.Error()
							} else {
								return bErr
							}
						}
					}
				}
				row.Eligible = row.Refusal == ""
				listing.Rows = append(listing.Rows, row)
			}
		} else {
			row.RemovedAt, row.ExpiresAt = time.Unix(0, entry.RemovedAt).UTC().Format(time.RFC3339Nano), time.Unix(0, entry.ExpiresAt).UTC().Format(time.RFC3339Nano)
			if e := a.foundationRestoreEligibility(ctx, chat, *entry); e != nil {
				row.RestoreRefusal = e.Error()
			} else {
				row.Restorable = true
			}
			listing.Removed = append(listing.Removed, row)
		}
		return nil
	}
	if only != "" {
		if chat, e := a.foundation.Chat(ctx, only); e == nil {
			if e = add(chat, nil); e != nil {
				return listing, e
			}
		} else if !errors.Is(e, sql.ErrNoRows) && !errors.Is(e, foundation.ErrChatDeleting) {
			return listing, e
		}
		entry, e := a.foundation.RecycleEntry(ctx, only)
		if e == nil {
			chat, e := a.foundation.RecycleChat(ctx, only, entry.Token)
			if e != nil {
				return listing, e
			}
			if e = add(chat, &entry); e != nil {
				return listing, e
			}
		} else if !errors.Is(e, sql.ErrNoRows) {
			return listing, e
		}
		return listing, nil
	} else {
		after := ""
		for {
			page, e := a.foundation.ListChats(ctx, after, 100)
			if e != nil {
				return listing, e
			}
			for _, chat := range page {
				if e = add(chat, nil); e != nil {
					return listing, e
				}
				after = chat.ID
			}
			if len(page) < 100 {
				break
			}
		}
	}
	after := ""
	for {
		page, e := a.foundation.ListRecycleEntries(ctx, after, 100)
		if e != nil {
			return listing, e
		}
		for _, entry := range page {
			chat, e := a.foundation.RecycleChat(ctx, entry.ChatID, entry.Token)
			if e != nil {
				return listing, e
			}
			if e = add(chat, &entry); e != nil {
				return listing, e
			}
			after = entry.ChatID
		}
		if len(page) < 100 {
			break
		}
	}
	sort.Slice(listing.Rows, func(i, j int) bool {
		if listing.Rows[i].LastActivity != listing.Rows[j].LastActivity {
			left, _ := time.Parse(time.RFC3339Nano, listing.Rows[i].LastActivity)
			right, _ := time.Parse(time.RFC3339Nano, listing.Rows[j].LastActivity)
			return left.Before(right)
		}
		return listing.Rows[i].SessionID < listing.Rows[j].SessionID
	})
	sort.Slice(listing.Removed, func(i, j int) bool {
		if listing.Removed[i].RemovedAt != listing.Removed[j].RemovedAt {
			left, _ := time.Parse(time.RFC3339Nano, listing.Removed[i].RemovedAt)
			right, _ := time.Parse(time.RFC3339Nano, listing.Removed[j].RemovedAt)
			return left.Before(right)
		}
		return listing.Removed[i].SessionID < listing.Removed[j].SessionID
	})
	return listing, nil
}
