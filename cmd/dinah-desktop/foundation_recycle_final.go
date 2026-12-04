package main

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"studio/internal/bus"
	"studio/internal/foundation"
)

func recycleNativeReason(reason string) string {
	reason = strings.ToValidUTF8(reason, "?")
	if len(reason) <= 950 {
		return reason
	}
	reason = reason[:950]
	for !utf8.ValidString(reason) {
		reason = reason[:len(reason)-1]
	}
	return reason + " (truncated)"
}

// finalizeClosedFoundationRecycle requires chatCleanupMu and a disposed runtime.
// It is private until live disposal, startup recovery and receiving are complete.
func (a *App) finalizeClosedFoundationRecycle(id string, reason foundation.RecycleFinalizationReason) (ChatCleanupResult, error) {
	ctx := context.Background()
	result := ChatCleanupResult{SessionID: id, Status: "deleted", ProgramCopies: []ChatProgramCopy{}}
	entry, err := a.foundation.RecycleEntry(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		removed, e := a.foundation.ChatTombstoned(ctx, id)
		if e != nil {
			return result, e
		}
		if removed {
			result.OK, result.ProviderCopyRemains = true, true
			result.ProviderDeletionReason = "Local deletion already completed; prior native-copy results are unavailable."
			return result, nil
		}
		return result, refuseChatCleanup("Only a Recycle Bin entry can be permanently deleted.")
	}
	if err != nil {
		return result, err
	}
	if live := a.session(id); live != nil && (live.Open() || live.Working() || live.Receiving()) {
		return result, refuseChatCleanup("The chat runtime must be disposed before final deletion.")
	}
	if entry.Phase != "erasing" {
		if err = a.foundation.BeginRecycleFinalization(ctx, id, entry.Token, reason, a.cleanupNow()); err != nil {
			return result, err
		}
		members := []foundation.RecycleAttachment{}
		after := ""
		for {
			page, e := a.foundation.RecycleAttachments(ctx, id, entry.Token, after, 32)
			if e != nil {
				return result, e
			}
			members = append(members, page...)
			if len(page) < 32 {
				break
			}
			after = page[len(page)-1].SessionID
		}
		sort.Slice(members, func(i, j int) bool {
			if members[i].OrderKnown != members[j].OrderKnown {
				return members[i].OrderKnown
			}
			if members[i].Order != members[j].Order {
				return members[i].Order < members[j].Order
			}
			return members[i].SessionID < members[j].SessionID
		})
		for _, member := range members {
			outcome := member.NativeResult
			if outcome == nil {
				outcome = &foundation.RecycleNativeResult{Deletion: "unknown", CopyRemains: true}
				if member.Provider == "" || member.NativeID == "" {
					outcome.Reason = "The program's native identity is unknown; no deletion was attempted."
				} else {
					supported, e := a.cleanupDeleteProvider(LogicalChatMember{Provider: member.Provider, NativeID: member.NativeID})
					outcome.CopyRemains = !supported || e != nil
					if supported {
						outcome.Deletion = "supported"
					} else {
						outcome.Deletion = "unsupported"
						outcome.Reason = "This program has no available documented deletion; its copy remains."
					}
					if e != nil {
						if !supported {
							outcome.Deletion = "unknown"
						}
						outcome.Reason = "The program's copy may remain: " + e.Error()
					}
				}
				if !member.OrderKnown {
					outcome.Reason += " Creation order for this older copy is unknown."
				}
				outcome.Reason = recycleNativeReason(outcome.Reason)
				if e := a.foundation.RecordRecycleNativeResult(ctx, id, entry.Token, member.SessionID, *outcome); e != nil {
					return result, e
				}
			}
			copy := ChatProgramCopy{SessionID: member.SessionID, Provider: member.Provider, ProviderName: providerName(member.Provider), Deletion: outcome.Deletion, CopyRemains: outcome.CopyRemains, Reason: outcome.Reason}
			result.ProgramCopies = append(result.ProgramCopies, copy)
			if copy.CopyRemains {
				result.ProviderCopyRemains = true
				result.ProviderDeletionReason += copy.ProviderName + ": " + copy.Reason + " "
			}
		}
	} else {
		result.ProviderCopyRemains = true
		result.ProviderDeletionReason = "Native attempts completed before interruption; discarded detailed outcomes are unavailable."
	}
	route, err := a.foundation.RecycleFinalRoute(ctx, id, entry.Token)
	if err != nil {
		return result, err
	}
	a.revokeAppletSession(id)
	a.permissions().CancelSession(id)
	chat, err := a.foundation.RecycleChat(ctx, id, entry.Token)
	if err != nil {
		return result, err
	}
	a.cancelChatAppletWork(chat.Workspace, id)
	if err = a.updateSettings(func(saved *Settings) error { cleanupRemovePins(saved, []string{id}); return nil }); err != nil {
		return result, err
	}
	ui, err := a.ReadUIState()
	if err != nil {
		return result, err
	}
	delete(ui.Values, "dinah-draft:chat:"+id)
	if err = a.saveUIStateForCleanup(ui); err != nil {
		return result, err
	}
	if err = cleanupEraseNotifications([]string{id}); err != nil {
		return result, err
	}
	lease, err := a.nativeRuntime.acquire(ctx, nativeRuntimeKey{"session", id}, nativeRuntimeKey{"recipient", id})
	if err != nil {
		return result, err
	}
	err = errors.Join(eraseNativeRuntimeFile(lease.file("session", id)), eraseNativeRuntimeFile(lease.file("recipient", id)))
	lease.release()
	if err != nil {
		return result, err
	}
	if a.queueStore != nil {
		if err = a.queueStore.Erase(id); err != nil {
			return result, err
		}
	}
	if err = a.chatLogs().Erase(id); err != nil {
		return result, err
	}
	if route.Owns {
		if err = a.busHost().With(func(b *bus.Bus) error {
			if route.Successor != "" {
				return b.RestoreRecipient(ctx, route.Recipient)
			}
			if route.Dormant {
				return b.BinRecipient(ctx, route.Recipient)
			}
			return b.ForgetBinnedRecipient(ctx, route.Recipient)
		}); err != nil {
			return result, err
		}
	}
	for {
		done, e := a.foundation.FinalizeRecycleBatch(ctx, id, entry.Token)
		if e != nil {
			return result, e
		}
		if done {
			break
		}
	}
	result.OK = true
	a.sendTeamStates()
	a.sendChatStates()
	a.emit("chat:finalized", map[string]any{"sessionId": id, "sessionIds": []string{id}, "result": result})
	return result, nil
}
