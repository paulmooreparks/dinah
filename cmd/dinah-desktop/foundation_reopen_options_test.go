package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/bus"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

const (
	offeredModels = `[{"value":"initial","name":"Initial"},{"value":"changed","name":"Changed"}]`
	effortChoices = `[{"value":"low","name":"Low"},{"value":"high","name":"High"}]`
)

// reopenFixture is a chat the import made, closed, on a foundation profile: its
// active provider session has native (empty for an unprompted pending handoff) and
// the saved options. The provider offers the options in offered. Everything is
// invented.
type reopenFixture struct {
	a     *App
	peer  *foundationDispatchPeer
	chat  foundation.Chat
	ws    string
	sent  chan acp.PromptParams
	store *foundation.Store
}

func newReopenFixture(t *testing.T, provider, native, saved string, offered []acp.ConfigOption) *reopenFixture {
	t.Helper()
	a, base := providerTestApp(t)
	root := t.TempDir()
	if err := foundation.InitFresh(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	a.foundation = store
	peer := &foundationDispatchPeer{testProviderConnection: base, dispatched: make(chan acp.PromptParams, 4), response: make(chan struct{})}
	t.Cleanup(func() {
		select {
		case <-peer.response:
		default:
			close(peer.response)
		}
		a.turnIO().Close(testWait)
	})
	base.newIDs = []string{"new-native"}
	base.options = offered
	sent := make(chan acp.PromptParams, 8)
	wrapped := &parityWakePeer{foundationDispatchPeer: peer, ordinary: sent}
	caps := acp.AgentCapabilities{LoadSession: true}
	caps.SessionCapabilities.Resume = &struct{}{}
	a.runtime.PutProviderLocked(provider, newTestProvider(wrapped, acp.InitializeResult{AgentCapabilities: caps}))
	a.settings.DefaultProvider = provider
	ws := t.TempDir()
	chat, err := store.CreateChat(t.Context(), foundation.Chat{ID: "stable-reopen", Workspace: ws, Title: "Invented imported chat"})
	if err != nil {
		t.Fatal(err)
	}
	session := foundation.ProviderSession{ID: "imported-attachment", ChatID: chat.ID, Provider: provider, NativeID: native}
	if saved != "" {
		session.Options = json.RawMessage(saved)
	}
	if err = store.AttachSession(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	if _, err = store.AppendMessage(t.Context(), foundation.MessageInput{ChatID: chat.ID, SessionID: "imported-attachment", EventID: "task", Role: "you", Text: strings.NewReader("Invented earlier message")}); err != nil {
		t.Fatal(err)
	}
	chat, err = store.Chat(t.Context(), chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	a.connectGraceOverride = time.Millisecond
	return &reopenFixture{a: a, peer: peer, chat: chat, ws: ws, sent: sent, store: store}
}

// wait puts a message on the bus for the chat while it is closed, as a request to
// the group its lead is in.
func (f *reopenFixture) wait(t *testing.T, text string) {
	t.Helper()
	if err := f.a.busHost().With(func(b *bus.Bus) error {
		recipient, err := b.RegisterSession(t.Context(), f.chat.ID, f.ws, "Invented imported chat")
		if err != nil {
			return err
		}
		sender, err := b.RegisterSession(t.Context(), "window-invented-sender", f.ws, "Invented sender")
		if err != nil {
			return err
		}
		group, err := b.SetLead(t.Context(), sender.ID, recipient.ID)
		if err != nil {
			return err
		}
		room, err := b.Room(t.Context(), group)
		if err != nil {
			return err
		}
		if err = b.EndSession(t.Context(), recipient.ID); err != nil {
			return err
		}
		_, err = b.SendMentioning(t.Context(), bus.Sender{Session: &sender}, "#"+room.Name, text, nil, 0, []string{recipient.ID})
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// delivered runs the wake and delivery rounds until the waiting message reaches the
// chat's new session, which is how a background opening delivers it.
func (f *reopenFixture) delivered(t *testing.T, text string) {
	t.Helper()
	close(f.peer.response)
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if err := f.a.busHost().With(func(b *bus.Bus) error {
			f.a.busCoordinator().ConnectWaking(t.Context(), b)
			f.a.busCoordinator().DeliverRound(t.Context(), b)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		select {
		case p := <-f.sent:
			for _, block := range p.Prompt {
				if strings.Contains(block.Text, text) {
					return
				}
			}
		case <-deadline.C:
			t.Fatal("the waiting message was not delivered")
		case <-tick.C:
		}
	}
}

func (f *reopenFixture) savedOptions(t *testing.T) map[string]string {
	t.Helper()
	chat, err := f.store.Chat(t.Context(), f.chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	session, err := f.store.Session(t.Context(), chat.ActiveSessionID)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(session.Options, &raw)
	out := map[string]string{}
	for k, v := range raw {
		var s string
		_ = json.Unmarshal(v, &s)
		out[k] = s
	}
	return out
}

func modelOffer() acp.ConfigOption {
	return acp.ConfigOption{ID: "model", Name: "Model", Category: "model", Type: "select", CurrentValue: json.RawMessage(`"initial"`), Options: json.RawMessage(offeredModels)}
}

func effortOffer(current string) acp.ConfigOption {
	return acp.ConfigOption{ID: "effort", Name: "Effort", Type: "select", CurrentValue: json.RawMessage(`"` + current + `"`), Options: json.RawMessage(effortChoices)}
}

func requireNote(t *testing.T, notes []string, parts ...string) {
	t.Helper()
	for _, n := range notes {
		ok := true
		for _, p := range parts {
			ok = ok && strings.Contains(n, p)
		}
		if ok {
			return
		}
	}
	t.Fatalf("no note has %q: %q", parts, notes)
}

// A chat the import left without a provider session, and a chat whose stored
// session the provider says it does not have, both open again on a new session. A
// setting other than the model that the new session does not offer is left at the
// provider's value, the chat says so, the saved choice is kept, and the message
// that was waiting is delivered.
func TestAnImportedChatOpensWhenASettingIsNotOffered(t *testing.T) {
	for name, native := range map[string]string{"no provider session": "", "provider reports its session missing": "stored-native"} {
		t.Run(name, func(t *testing.T) {
			f := newReopenFixture(t, "codex", native, `{"model":"initial","effort":"high"}`, []acp.ConfigOption{modelOffer()})
			if native != "" {
				f.peer.resumeErr = &acp.Error{Code: acp.CodeResourceNotFound, Message: "invented session no longer exists"}
			}
			f.wait(t, "INVENTED WAITING MESSAGE")
			info, err := f.a.OpenSessionAt(f.ws, f.chat.ID)
			if err != nil {
				t.Fatalf("the chat was refused: %v", err)
			}
			requireNote(t, info.Notes, "effort", "high")
			if got := f.savedOptions(t); got["effort"] != "high" || got["model"] != "initial" {
				t.Fatalf("the saved choices were not kept: %v", got)
			}
			if s := f.a.session(f.chat.ID); s == nil || !s.Open() {
				t.Fatal("the chat is not open")
			}
			f.delivered(t, "INVENTED WAITING MESSAGE")
		})
	}
}

// A setting the new session does not answer for in time is left at the provider's
// value. The note says it was not answered, not that it is unavailable, and the
// saved choice is asked for again the next time.
func TestAnImportedChatOpensWhenASettingIsNotAnsweredInTime(t *testing.T) {
	f := newReopenFixture(t, "codex", "", `{"model":"initial","effort":"high"}`, []acp.ConfigOption{modelOffer(), effortOffer("low")})
	_, entered, answered := heldSettings(t, f.peer.testProviderConnection)
	f.a.optionService().RestoreLimit = 40 * time.Millisecond
	f.wait(t, "INVENTED WAITING MESSAGE")
	info, err := f.a.OpenSessionAt(f.ws, f.chat.ID)
	if err != nil {
		t.Fatalf("the chat was refused: %v", err)
	}
	requireSettingsReplyStillHeld(t, entered, answered)
	requireNote(t, info.Notes, "did not answer", "Effort")
	for _, n := range info.Notes {
		if strings.Contains(n, "available") || strings.Contains(n, "isn't offered") {
			t.Fatalf("the note says the setting is unavailable: %q", n)
		}
	}
	requireNote(t, info.Notes, "asks again")
	if got := f.savedOptions(t); got["effort"] != "high" {
		t.Fatalf("the saved choice was not kept: %v", got)
	}
}

// A saved model that is not offered is never replaced silently. A stored
// substitution is used and said. With neither, the opening stops and offers the
// choice, and Open With then opens the chat with the value chosen.
func TestAnImportedChatWithAModelThatIsNotOffered(t *testing.T) {
	t.Run("a stored substitute", func(t *testing.T) {
		f := newReopenFixture(t, "codex", "", `{"model":"gone"}`, []acp.ConfigOption{modelOffer()})
		f.a.settings.OptionSubstitutions = OptionSubstitutions{"codex": {{Option: "model", From: json.RawMessage(`"gone"`), FromName: "Gone", To: json.RawMessage(`"changed"`), ToName: "Changed"}}}
		info, err := f.a.OpenSessionAt(f.ws, f.chat.ID)
		if err != nil {
			t.Fatalf("the chat was refused: %v", err)
		}
		requireNote(t, info.Notes, "Changed", "Gone")
		if got := f.savedOptions(t); got["model"] != "gone" {
			t.Fatalf("the saved model was not kept: %v", got)
		}
	})
	t.Run("an equivalent the provider names the same", func(t *testing.T) {
		f := newReopenFixture(t, "claude", "", `{"model":"old-id"}`, []acp.ConfigOption{modelOffer()})
		f.a.settings.ProviderCatalogs = map[string][]acp.ConfigOption{"claude": {{ID: "model", Category: "model", Type: "select", CurrentValue: json.RawMessage(`"old-id"`),
			Options: json.RawMessage(`[{"value":"old-id","name":"Changed"}]`)}}}
		info, err := f.a.OpenSessionAt(f.ws, f.chat.ID)
		if err != nil {
			t.Fatalf("the chat was refused: %v", err)
		}
		if info.ID != f.chat.ID {
			t.Fatal("another chat opened")
		}
		s := f.a.session(f.chat.ID)
		if s == nil || !s.Open() {
			t.Fatal("the chat is not open")
		}
		// The new session was given the model the provider names the same, and no other.
		given := []string{}
		for _, call := range f.peer.calls.Snapshot() {
			if p, ok := call.params.(acp.SetConfigOptionParams); ok && call.method == "session/set_config_option" && p.ConfigID == "model" {
				raw, _ := json.Marshal(p.Value)
				given = append(given, string(raw))
			}
		}
		if len(given) != 1 || given[0] != `"changed"` {
			t.Fatalf("the new session was given the models %v, want only \"changed\"", given)
		}
		var current string
		for _, o := range s.Options() {
			if o.ID == "model" {
				_ = json.Unmarshal(o.CurrentValue, &current)
			}
		}
		if current != "changed" {
			t.Fatalf("the chat shows the model %q, want changed", current)
		}
	})
	t.Run("neither", func(t *testing.T) {
		f := newReopenFixture(t, "codex", "", `{"model":"gone"}`, []acp.ConfigOption{modelOffer()})
		f.wait(t, "INVENTED WAITING MESSAGE")
		_, err := f.a.OpenSessionAt(f.ws, f.chat.ID)
		var unoffered *sessionhost.UnofferedOptionError
		if !errors.As(err, &unoffered) {
			t.Fatalf("the opening did not stop with the choice: %v", err)
		}
		if s := f.a.session(f.chat.ID); s != nil && s.Open() {
			t.Fatal("the chat opened with a model nobody chose")
		}
		info, err := f.a.OpenSessionWith(f.ws, f.chat.ID, "model", json.RawMessage(`"changed"`), false)
		if err != nil {
			t.Fatalf("Open With did not open the chat: %v", err)
		}
		if info.ID != f.chat.ID {
			t.Fatal("another chat opened")
		}
		if got := f.savedOptions(t); got["model"] != "changed" {
			t.Fatalf("the chosen model is not the chat's own: %v", got)
		}
		f.delivered(t, "INVENTED WAITING MESSAGE")
	})
}

// A chat with no saved options is given the provider's present defaults. A default
// setting that the new session does not offer does not refuse the chat, and is not
// kept as if the person had chosen it for this chat. A default model that is not
// offered stops with the choice.
func TestAnImportedChatWithNoSavedOptionsOpensWhateverTheDefaultsAre(t *testing.T) {
	f := newReopenFixture(t, "codex", "", "null", []acp.ConfigOption{modelOffer()})
	f.a.settings.ProviderDefaults = map[string]map[string]json.RawMessage{"codex": {"effort": json.RawMessage(`"high"`)}}
	if _, err := f.a.OpenSessionAt(f.ws, f.chat.ID); err != nil {
		t.Fatalf("a default that is not offered refused the chat: %v", err)
	}
	if got := f.savedOptions(t); got["effort"] != "" {
		t.Fatalf("a default nobody chose was kept as the chat's own: %v", got)
	}
	g := newReopenFixture(t, "codex", "", "null", []acp.ConfigOption{modelOffer()})
	g.a.settings.ProviderDefaults = map[string]map[string]json.RawMessage{"codex": {"model": json.RawMessage(`"gone"`)}}
	_, err := g.a.OpenSessionAt(g.ws, g.chat.ID)
	var unoffered *sessionhost.UnofferedOptionError
	if !errors.As(err, &unoffered) {
		t.Fatalf("a default model that is not offered did not stop with the choice: %v", err)
	}
}

// A switch the person chose still refuses when the destination does not confirm a
// setting: only the reopening of a chat passes the reopening context.
func TestASwitchThePersonChoseStillRefusesASubstitution(t *testing.T) {
	f := newReopenFixture(t, "codex", "", `{"model":"initial","effort":"high"}`, []acp.ConfigOption{modelOffer()})
	preview, err := f.a.foundationSwitchPreview(f.chat.ID, "codex")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.a.foundationContinue(f.chat.ID, "codex", preview.Revision, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "did not confirm") {
		t.Fatalf("a chosen switch with a setting not offered was accepted: %v", err)
	}
	if got := f.savedOptions(t); got["effort"] != "high" {
		t.Fatalf("a refused switch changed the saved options: %v", got)
	}
}

// The message that waited for an imported chat is delivered by the background
// opening itself, with nobody there to open the chat, when a setting is not offered.
func TestABackgroundOpeningDeliversToAnImportedChatWhoseSettingIsNotOffered(t *testing.T) {
	f := newReopenFixture(t, "codex", "", `{"model":"initial","effort":"high"}`, []acp.ConfigOption{modelOffer()})
	f.a.ChatWindows(nil)
	f.wait(t, "INVENTED WAITING MESSAGE")
	f.delivered(t, "INVENTED WAITING MESSAGE")
	if got := f.savedOptions(t); got["effort"] != "high" {
		t.Fatalf("the saved choice was not kept: %v", got)
	}
}

// Open With for a model that is not offered, with "always", opens the chat with the
// chosen model and stores the choice as a substitution for the provider, so that
// the next chat with the same saved model opens with it, and says so.
func TestOpenWithAlwaysOnAnImportedChatStoresTheSubstitution(t *testing.T) {
	f := newReopenFixture(t, "codex", "", `{"model":"gone"}`, []acp.ConfigOption{modelOffer()})
	if _, err := f.a.OpenSessionAt(f.ws, f.chat.ID); err == nil {
		t.Fatal("the chat opened with a model nobody chose")
	}
	if _, err := f.a.OpenSessionWith(f.ws, f.chat.ID, "model", json.RawMessage(`"changed"`), true); err != nil {
		t.Fatalf("Open With did not open the chat: %v", err)
	}
	f.a.mu.Lock()
	stored := append([]OptionSubstitution(nil), f.a.settings.OptionSubstitutions["codex"]...)
	f.a.mu.Unlock()
	if len(stored) != 1 || string(stored[0].From) != `"gone"` || string(stored[0].To) != `"changed"` || stored[0].Option != "model" {
		t.Fatalf("the choice was not stored as a substitution: %+v", stored)
	}
	// A second imported chat with the same saved model now opens with the substitute, and says so.
	g := newReopenFixture(t, "codex", "", `{"model":"gone"}`, []acp.ConfigOption{modelOffer()})
	g.a.settings.OptionSubstitutions = OptionSubstitutions{"codex": stored}
	info, err := g.a.OpenSessionAt(g.ws, g.chat.ID)
	if err != nil {
		t.Fatalf("the stored substitution was not used: %v", err)
	}
	requireNote(t, info.Notes, "Changed")
}
