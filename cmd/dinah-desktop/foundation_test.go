package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/foundation"
	"studio/internal/programs"
	"studio/internal/sessionhost"
)

func TestFoundationNormalEntryGuard(t *testing.T) {
	oldOverride, oldRoot, oldSelected := configOverride, applicationStateDir, foundationProfileSelected
	t.Cleanup(func() {
		configOverride = oldOverride
		applicationStateDir = oldRoot
		foundationProfileSelected = oldSelected
	})
	configOverride = t.TempDir()
	sentinel := filepath.Join(configOverride, "keep.txt")
	os.WriteFile(sentinel, []byte("unchanged"), 0600)
	t.Setenv(product.ShellEntryVar(), filepath.Join(t.TempDir(), "entry.txt"))
	foundationProfileSelected = true // A previous selection cannot authorize this refusal to log.
	if err := initializeStateDirectory(programs.StartWindow); err == nil {
		t.Fatal("unmarked profile accepted")
	} else {
		showStartupFailure(err)
	}
	files, _ := os.ReadDir(configOverride)
	if len(files) != 1 {
		t.Fatal("unmarked profile mutated")
	}
	configOverride = t.TempDir()
	if err := foundation.InitFresh(context.Background(), configOverride); err != nil {
		t.Fatal(err)
	}
	if err := initializeStateDirectory(programs.StartWindow); err != nil {
		t.Fatal(err)
	}
	// A legacy-looking file is never consulted or converted by the fresh entry.
	os.Mkdir(filepath.Join(configOverride, "conversations"), 0700)
	os.WriteFile(filepath.Join(configOverride, "conversations", "sentinel.json"), []byte("invalid old JSON must remain untouched"), 0600)
	a := NewApp()
	if a.startupErr != nil || a.foundation == nil {
		t.Fatal(a.startupErr)
	}
	defer a.foundation.Close()
	defer a.queueStore.Close()
	defer a.busHost().CloseHandle()
	if _, err := a.SavedChats(); err != nil {
		t.Fatal(err)
	}
	files, _ = os.ReadDir(filepath.Join(configOverride, "conversations"))
	if len(files) != 1 {
		t.Fatal("legacy-looking data changed")
	}
	if !a.State().Foundation {
		t.Fatal("fresh path not selected")
	}
}

func TestFoundationStableNativeCaptureRouting(t *testing.T) {
	a, conn := providerTestApp(t)
	root := t.TempDir()
	ctx := context.Background()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a.foundation = store
	transport := &foundationPromptProbe{testProviderConnection: conn, sent: make(chan struct{}, 1)}
	initial := a.runtime.ProviderLocked("codex").Initialization()
	initial.AgentCapabilities.SessionCapabilities.Close = &struct{}{}
	a.runtime.PutProviderLocked("codex", newTestProvider(transport, initial))
	conn.newIDs = []string{"codex:native-different"}
	conn.options = []acp.ConfigOption{{ID: "model", Name: "Model", Category: "model", Type: "select", CurrentValue: json.RawMessage(`"invented-model"`), Options: json.RawMessage(`[{"value":"invented-model","name":"First model"},{"value":"invented-next-model","name":"Second model"}]`)}}
	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	identity, err := a.foundationSavedIdentity(sessionhost.Identity{ID: info.ID})
	if err != nil {
		t.Fatal(err)
	}
	if identity.ID == identity.NativeID || identity.ProviderSessionID == "" {
		t.Fatal("identity split absent")
	}
	s := a.session(info.ID)
	if s == nil {
		t.Fatal("new chat runtime missing")
	}
	if s.BusID() != info.ID || a.chatOfBus(info.ID) != info.ID || a.busIdentityOf(s) != info.ID {
		t.Fatal("chat and bus identity diverged")
	}
	if a.settings.BusSessions[info.ID] != "" {
		t.Fatal("foundation identity stored in legacy bus mapping")
	}
	if _, err = a.optionService().Set(s.ID(), "model", json.RawMessage(`"invented-next-model"`)); err != nil {
		t.Fatal(err)
	}
	attachment, err := store.Session(ctx, identity.ProviderSessionID)
	if err != nil || attachment.Model != "invented-next-model" {
		t.Fatal("attachment options were not retained", attachment, err)
	}

	h := a.newAgentHandler()
	h.BindConnection(transport)
	raw := json.RawMessage(`{"sessionId":"codex:native-different","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Invented captured answer"}}}`)
	h.Notify("session/update", raw)
	a.transcriptCapture().CommitTurn(s, map[string]any{"sessionId": s.ID(), "stopReason": "end_turn"})
	page, err := store.ReadMessages(ctx, s.ID(), 0, 64)
	if err != nil || len(page.Messages) != 1 || page.Messages[0].Text != "Invented captured answer" {
		t.Fatalf("capture %+v %v", page, err)
	}
	wrong := newTestProviderConnection()
	h.BindConnection(wrong)
	h.Notify("session/update", raw)
	page, err = store.ReadMessages(ctx, s.ID(), 0, 64)
	if err != nil || len(page.Messages) != 1 {
		t.Fatal("cross-connection update captured", err)
	}
	h.BindConnection(transport)
	pictureKey, _, err := store.StartMessage(ctx, foundation.MessageInput{ChatID: s.ID(), SessionID: identity.ProviderSessionID, EventID: "deletion-safety-picture", Role: "you"})
	if err != nil {
		t.Fatal(err)
	}
	pictureBytes := []byte("invented protected picture")
	picture, err := store.AddPicture(ctx, pictureKey, "image/png", bytes.NewReader(pictureBytes))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CompleteMessage(ctx, pictureKey); err != nil {
		t.Fatal(err)
	}
	file, err := store.OpenPicture(ctx, pictureKey, picture.Hash)
	if err != nil {
		t.Fatal(err)
	}
	retained, err := io.ReadAll(file)
	file.Close()
	if err != nil || !bytes.Equal(retained, pictureBytes) {
		t.Fatal("stored picture mismatch", err)
	}
	if _, err = a.ReadChatDisplay(s.ID()); err != nil {
		t.Fatal("history unreadable before send", err)
	}
	if err = a.turnIO().CancelConversation(s); err != nil {
		t.Fatal(err)
	}
	if err = a.Send(s.ID(), "Invented user request", nil, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-transport.sent:
	case <-time.After(5 * time.Second):
		t.Fatal("send did not reach native adapter")
	}
	if !a.turnIO().Close(5 * time.Second) {
		t.Fatal("send did not finish")
	}
	a.runtime.SetWindowsLocked(nil)
	s.ParkAt(func() time.Time { return time.Now() })
	if !a.closedSessions().EndNow(s.ID(), "foundation test") {
		t.Fatal("close did not reach native adapter")
	}

	found := map[string]bool{}
	for _, call := range conn.calls.Snapshot() {
		data, _ := json.Marshal(call.params)
		var address struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(data, &address)
		if address.SessionID == identity.ID {
			t.Fatal("stable ID sent on transport", call.method)
		}
		if strings.Contains(string(data), identity.NativeID) {
			found[call.method] = true
		}
	}
	for _, method := range []string{"session/cancel", "session/prompt", "session/close", "session/set_config_option"} {
		if !found[method] {
			t.Fatal("missing native call", method)
		}
	}
	a.runtime.RemoveConversationLocked(s.ID())
	restored, err := a.foundationSavedIdentity(sessionhost.Identity{ID: s.ID()})
	if err != nil || restored.NativeID != identity.NativeID || restored.ID != identity.ID {
		t.Fatal(restored, err)
	}
	before := len(conn.calls.Snapshot())
	if _, err = a.OpenSessionAt(identity.Cwd, s.ID()); err != nil {
		t.Fatal("stored native session did not reconnect", err)
	}
	loaded := false
	for _, call := range conn.calls.Snapshot()[before:] {
		if call.method == "session/new" || call.method == "session/prompt" {
			t.Fatal("ordinary reconnect allocated or prompted")
		}
		if call.method == "session/load" {
			loaded = true
		}
	}
	if !loaded {
		t.Fatal("stored native session was not loaded")
	}
	if _, err = a.ReadChatDisplay(s.ID()); err != nil {
		t.Fatal("saved history unreadable after reconnect", err)
	}
}

type foundationPromptProbe struct {
	*testProviderConnection
	sent chan struct{}
}

func (c *foundationPromptProbe) Call(ctx context.Context, method string, params, out any) error {
	err := c.testProviderConnection.Call(ctx, method, params, out)
	if method == "session/prompt" {
		select {
		case c.sent <- struct{}{}:
		default:
		}
	}
	return err
}
