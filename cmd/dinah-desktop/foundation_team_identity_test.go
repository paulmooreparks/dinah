package main

import (
	"context"
	"encoding/json"
	"strings"
	"studio/internal/bus"
	"studio/internal/foundation"
	"testing"
)

func TestFoundationTeamIdentityWithoutLegacyMaps(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		name := "nil"
		if conflict {
			name = "conflicting"
		}
		t.Run(name, func(t *testing.T) {
			a, _, _ := openFoundationDeleteTestApp(t)
			ws := t.TempDir()
			if _, err := a.SetWorkspace(ws); err != nil {
				t.Fatal(err)
			}
			lead, err := a.CreateNamedChat(ws, "codex", "", "Invented Foundation Lead")
			if err != nil {
				t.Fatal(err)
			}
			member, err := a.CreateNamedChat(ws, "codex", "", "Invented Foundation Member")
			if err != nil {
				t.Fatal(err)
			}
			a.settings.BusSessions = nil
			if conflict {
				a.settings.BusSessions = map[string]string{lead.ID: "invented-wrong-lead", member.ID: "invented-wrong-member"}
			}
			for _, id := range []string{lead.ID, member.ID} {
				if got := a.knownBusID(id); got != id {
					t.Errorf("known foundation bus identity=%q, want %q", got, id)
				}
			}
			group, err := a.SetTeamLead(member.ID, lead.ID)
			if err != nil {
				t.Fatal(err)
			}
			team, err := a.Team(lead.ID)
			if err != nil {
				t.Fatal(err)
			}
			if team.Group != group || team.Lead.Chat != lead.ID || team.Lead.Bus != lead.ID || len(team.Members) != 1 || team.Members[0].Chat != member.ID || team.Members[0].Bus != member.ID {
				t.Fatalf("team lost stable identity: %+v", team)
			}
			parent, err := a.ChatLead(member.ID)
			if err != nil || parent == nil || parent.Chat != lead.ID {
				t.Fatalf("member lead: %+v %v", parent, err)
			}
			if err := a.ClearTeamLead(member.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFoundationKnownBusIdentityRequiresDurableAndRegisteredChat(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	ctx := context.Background()
	ws := t.TempDir()
	c, err := store.CreateChat(ctx, foundation.Chat{Workspace: ws, Title: "Invented unregistered"})
	if err != nil {
		t.Fatal(err)
	}
	if got := a.knownBusID(c.ID); got != "" {
		t.Fatalf("unregistered durable chat accepted: %q", got)
	}
	if err := a.busHost().With(func(b *bus.Bus) error { _, err := b.KnowSession(ctx, "invented-bus-only", ws, "Bus only"); return err }); err != nil {
		t.Fatal(err)
	}
	a.settings.BusSessions = map[string]string{"invented-missing": "invented-bus-only"}
	if got := a.knownBusID("invented-missing"); got != "" {
		t.Fatalf("missing durable identity accepted: %q", got)
	}
	if err := a.busHost().With(func(b *bus.Bus) error {
		_, err := b.KnowSession(ctx, c.ID, t.TempDir(), c.Title)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := a.knownBusID(c.ID); got != "" {
		t.Fatalf("another workspace's recipient accepted: %q", got)
	}
	if err := store.DeleteChat(ctx, c.ID, c.Generation); err != nil {
		t.Fatal(err)
	}
	if got := a.knownBusID(c.ID); got != "" {
		t.Fatalf("deleted durable identity accepted: %q", got)
	}
}

func TestFoundationMetadataIgnoresConflictingLegacyMaps(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	ws := t.TempDir()
	if _, err := a.SetWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	info, err := a.CreateNamedChat(ws, "codex", "", "Invented Durable Title")
	if err != nil {
		t.Fatal(err)
	}
	a.settings.SessionTitles = map[string]string{info.ID: "Wrong legacy title"}
	a.settings.BusSessions = map[string]string{info.ID: "Wrong legacy recipient"}
	a.settings.ChatBindings = map[string]string{info.ID: "Wrong legacy target"}
	if got := a.shownTitle(a.session(info.ID)); got != "Invented Durable Title" {
		t.Errorf("shown title=%q", got)
	}
	if got := a.relayLeadName(info.ID); got != "Invented Durable Title" {
		t.Errorf("relay title=%q", got)
	}
	if got := a.queueChatName(info.ID); got != "the chat Invented Durable Title" {
		t.Errorf("queue title=%q", got)
	}
	if got := a.nativeRecoveryKey(info.ID); got != info.ID {
		t.Errorf("recovery identity=%q", got)
	}
	if got := a.chatBindings(); len(got) != 0 {
		t.Errorf("foundation inherited continuation aliases: %v", got)
	}
	if got := a.stateSnapshot("invented").Titles[info.ID]; got == "Wrong legacy title" {
		t.Errorf("page state inherited legacy title")
	}
}

func TestFoundationClosedMetadataWithoutLegacyMaps(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		name := "nil"
		if conflict {
			name = "conflicting"
		}
		t.Run(name, func(t *testing.T) {
			a, store, _ := openFoundationDeleteTestApp(t)
			ctx := context.Background()
			ws := t.TempDir()
			if _, err := a.SetWorkspace(ws); err != nil {
				t.Fatal(err)
			}
			c, err := store.CreateChat(ctx, foundation.Chat{Workspace: ws, Title: "Invented Closed Durable"})
			if err != nil {
				t.Fatal(err)
			}
			if err = store.AttachSession(ctx, foundation.ProviderSession{ID: "invented-provider-session", ChatID: c.ID, Provider: "codex", NativeID: "codex:invented-native", Model: "durable-model", Options: json.RawMessage(`{"model":"durable-model","effort":"high"}`)}); err != nil {
				t.Fatal(err)
			}
			if err = a.busHost().With(func(b *bus.Bus) error { _, e := b.KnowSession(ctx, c.ID, ws, c.Title); return e }); err != nil {
				t.Fatal(err)
			}
			if conflict {
				a.settings.BusSessions = map[string]string{c.ID: "wrong-recipient", "legacy-alias": c.ID}
				a.settings.SessionTitles = map[string]string{c.ID: "wrong-title"}
				a.settings.SessionProviders = map[string]string{c.ID: "claude"}
				a.settings.SessionOptions = map[string]map[string]json.RawMessage{c.ID: {"model": json.RawMessage(`"wrong-model"`), "effort": json.RawMessage(`"wrong-effort"`)}}
				a.settings.RemovedChats = map[string]chatRemoval{c.ID: {Stage: "removed"}}
				a.settings.ChatBindings = map[string]string{c.ID: "wrong-head"}
				a.settings.MovedChats = map[string]movedChat{c.ID: {}}
				a.settings.Hidden = []string{c.ID}
				a.settings.JudgedTitles = map[string]JudgedTitle{c.ID: {Title: "wrong judged title"}}
				a.settings.NativeSessions = map[string]nativeSessionRecord{c.ID: {Provider: "claude", Prompted: true, LastFailed: true}}
				a.settings.NativeRecoveryAttempts = map[string]string{c.ID: "wrong attempt"}
				a.settings.ChatTransfers = map[string]chatTransfer{c.ID: {Source: c.ID, Target: "wrong target", Stage: "allocated"}}
				a.settings.ListedChats = map[string]listedChat{"invented-legacy-ghost": {Provider: "claude", Workspace: ws, Title: "wrong ghost"}}
			} else {
				a.settings.BusSessions = nil
				a.settings.SessionTitles = nil
				a.settings.SessionProviders = nil
				a.settings.SessionOptions = nil
			}
			a.mu.Lock()
			provider := a.chatProviderLocked(c.ID)
			values := a.chatOptionsLocked(c.ID)
			a.mu.Unlock()
			if provider != "codex" || string(values["effort"]) != `"high"` {
				t.Fatalf("durable settings lost: %q %s", provider, values)
			}
			if got := a.nativeRecoveryModel(c.ID, "codex"); got != "durable-model" {
				t.Errorf("model=%q", got)
			}
			route, err := a.waitingRoute(c.ID, "wrong-workspace")
			if err != nil || route.Target != c.ID || route.Recipient != c.ID || route.TargetRecipient != c.ID || route.Cwd != ws || route.Title != c.Title || route.Provider != "codex" {
				t.Fatalf("wake route=%+v err=%v", route, err)
			}
			if native, err := a.nativeRecord(c.ID); err != nil || native.Prompted || native.LastFailed {
				t.Errorf("legacy native record leaked: %+v %v", native, err)
			}
			if _, ok := a.judgedTitle(c.ID); ok {
				t.Error("legacy judged title leaked")
			}
			a.mu.Lock()
			snapshot, snapshotErr := a.metadataSettingsLocked(c.ID)
			a.mu.Unlock()
			if snapshotErr != nil {
				t.Fatal(snapshotErr)
			}
			cloned, err := snapshot.clone()
			if err != nil {
				t.Fatal(err)
			}
			copy := cloned.foundationChats[c.ID]
			copy.Session.Options[0] = ' '
			if snapshot.foundationChats[c.ID].Session.Options[0] != '{' {
				t.Error("detached metadata snapshots share option bytes")
			}
			encoded, err := json.Marshal(snapshot)
			if err != nil || strings.Contains(string(encoded), "codex:invented-native") {
				t.Fatalf("private native attachment metadata was serialized: %v", err)
			}
			if a.removedChat(c.ID) || a.nativeRemoved(c.ID) {
				t.Error("legacy removal overrode available durable chat")
			}
			if _, moved := a.movedHere(c.ID); moved {
				t.Error("legacy moved marker overrode durable chat")
			}
			if got := a.inboxMessage(bus.Message{FromSession: c.ID}); got.From != c.Title {
				t.Errorf("inbox title=%q", got.From)
			}
			found := false
			for _, e := range a.chatDirectory() {
				if e.SessionID == c.ID {
					found = true
					if e.Title != c.Title || e.Provider != "codex" {
						t.Errorf("closed directory entry=%+v", e)
					}
				}
			}
			if !found {
				t.Error("closed durable chat missing from directory")
			}
			if err := a.checkTaskChat(c.ID, false); err != nil {
				t.Errorf("task chat identity: %v", err)
			}
			if members, err := a.serviceChatCheck(c.ID, false); err != nil || members.ChatID != c.ID || members.Head != c.ID {
				t.Errorf("service chat identity=%+v err=%v", members, err)
			}
			graph, err := a.OrgChart()
			if err != nil {
				t.Errorf("foundation graph: %v", err)
			} else {
				found := false
				for _, row := range graph.Chats {
					if row.ChatID == c.ID {
						found = true
						if row.Title != c.Title || row.Head != c.ID {
							t.Errorf("graph identity=%+v", row)
						}
					}
				}
				if !found {
					t.Error("foundation graph omitted durable chat")
				}
			}
			if _, err = a.SetTeamLead(c.ID, "invented-unknown-lead"); err == nil {
				t.Error("unknown lead accepted")
			}
		})
	}
}
