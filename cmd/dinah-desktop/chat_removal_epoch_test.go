package main

import (
	"context"
	"strconv"
	"studio/internal/acp"
	"testing"
)

func TestChatRemovalOwnerCutoffAppliesWithoutPriorSessionSnapshot(t *testing.T) {
	for _, foundationMode := range []bool{false, true} {
		t.Run(map[bool]string{false: "legacy", true: "foundation"}[foundationMode], func(t *testing.T) {
			var a *App
			if foundationMode {
				a, _, _ = openFoundationDeleteTestApp(t)
			} else {
				a, _ = providerTestApp(t)
			}
			a.chatCleanupHooks.UnloadProvider = func(context.Context, string, string) (bool, error) { return true, nil }
			ws := t.TempDir()
			var id string
			if foundationMode {
				info, err := a.NewSessionAt(ws)
				if err != nil {
					t.Fatal(err)
				}
				id = info.ID
			} else {
				id = "codex:cutoff-fixture"
				cleanupFixtureChat(t, a, id, "codex", ws, "window-cutoff-fixture")
				if _, err := a.OpenSessionAt(ws, id); err != nil {
					t.Fatal(err)
				}
			}
			old := a.session(id)
			oldEpoch, err := strconv.ParseUint(old.InfoVersioned().StateEpoch, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			// The receiving page only got the whole-window state; the old
			// session owner is intentionally not part of its accepted record.
			_ = a.ChatStates()
			var removed, restored map[string]string
			a.sink = func(name string, data any) {
				switch name {
				case "chat:removed":
					removed = data.(map[string]string)
				case "chat:restored":
					restored = data.(map[string]string)
				}
			}
			result := a.RemoveChats([]string{id})
			if len(result) != 1 || !result[0].OK {
				t.Fatal(result)
			}
			if removed == nil || removed["sessionId"] != id {
				t.Fatal("missing removal event", removed)
			}
			cutoff, err := strconv.ParseUint(removed["retiredThroughEpoch"], 10, 64)
			if err != nil || cutoff <= oldEpoch || result[0].RetiredThroughEpoch != removed["retiredThroughEpoch"] {
				t.Fatalf("removal cutoff must cover unseen prior owner %d: %q", oldEpoch, removed["retiredThroughEpoch"])
			}
			delayed := old.InfoVersioned()
			if delayed.StateEpoch != strconv.FormatUint(oldEpoch, 10) {
				t.Fatal("retired owner epoch changed")
			}
			if duplicate := a.RemoveChats([]string{id}); len(duplicate) != 1 || !duplicate[0].OK || duplicate[0].RetiredThroughEpoch != removed["retiredThroughEpoch"] {
				t.Fatal("repeat removal changed cutoff", duplicate)
			}
			if _, err := a.OpenSessionAt(ws, id); err == nil {
				t.Fatal("removed chat reopened")
			}
			if result := a.RestoreRemovedChat(id); !result.OK || result.RetiredThroughEpoch != removed["retiredThroughEpoch"] {
				t.Fatal(result)
			}
			if restored == nil || restored["retiredThroughEpoch"] != removed["retiredThroughEpoch"] {
				t.Fatal("restore lost cutoff", restored, removed)
			}
			// A second real recycle of a restored but never reopened chat
			// advances the boundary without constructing another conversation.
			if result := a.RemoveChats([]string{id}); len(result) != 1 || !result[0].OK {
				t.Fatal(result)
			}
			second, err := strconv.ParseUint(removed["retiredThroughEpoch"], 10, 64)
			if err != nil || second <= cutoff {
				t.Fatal("second genuine removal did not advance", second, cutoff, err)
			}
			cutoff = second
			if result := a.RestoreRemovedChat(id); !result.OK || result.RetiredThroughEpoch != removed["retiredThroughEpoch"] {
				t.Fatal(result)
			}
			// Legacy cleanup can release its last provider. Reinstall the
			// invented connection, never start the person's actual provider.
			if a.runtime.ProviderLocked("codex") == nil {
				a.runtime.PutProviderLocked("codex", newTestProvider(newTestProviderConnection(), acp.InitializeResult{AgentCapabilities: acp.AgentCapabilities{LoadSession: true}}))
			}
			current, err := a.OpenSessionAt(ws, id)
			if err != nil {
				t.Fatal(err)
			}
			currentEpoch, err := strconv.ParseUint(current.StateEpoch, 10, 64)
			if err != nil || currentEpoch <= cutoff {
				t.Fatal("new owner was not above removal cutoff", current.StateEpoch, cutoff)
			}
			if a.session(id) == old {
				t.Fatal("restore retained the retired conversation owner")
			}
			// Ordinary closure must not allocate another retirement fence.
			init := a.runtime.ProviderLocked("codex").Initialization()
			init.AgentCapabilities.SessionCapabilities.Close = &struct{}{}
			setTestInitialization(a, "codex", init)
			removed, restored = nil, nil
			a.ChatWindows(nil)
			if !a.closedSessions().EndNow(id, "invented ordinary close") {
				t.Fatal("ordinary close failed")
			}
			if removed != nil || restored != nil || a.retiredThroughEpoch(id) != strconv.FormatUint(cutoff, 10) {
				t.Fatal("ordinary close changed retirement boundary")
			}
			if _, err := a.OpenSessionAt(ws, id); err != nil {
				t.Fatal("ordinary closed chat did not reopen", err)
			}
		})
	}
}
