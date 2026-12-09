package sessionhost

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"studio/internal/foundation"
	"sync"
	"testing"
)

func foundationReplyFixture(t *testing.T) (*Conversation, *TranscriptCapture, *foundation.Store) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	chat, err := store.CreateChat(ctx, foundation.Chat{ID: "stable-chat", Workspace: t.TempDir(), Title: "Invented reply"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(ctx, foundation.ProviderSession{ID: "provider-attachment", ChatID: chat.ID, Provider: "fixture", NativeID: "different-native"}); err != nil {
		t.Fatal(err)
	}
	s := NewConversation(Identity{ID: chat.ID, NativeID: "different-native", ProviderSessionID: "provider-attachment", Provider: "fixture", Cwd: chat.Workspace}, InitialActivity{Open: true}, false, true)
	c := NewTranscriptCapture(&sync.Mutex{}, TranscriptCaptureHost{Foundation: &FoundationCapture{Store: store}, VisibleText: func(text string) string { return strings.ReplaceAll(text, "concealed", "") }, RedactText: func(s string) string { return s }, Log: func(string, string, string, ...any) {}, Emit: func(string, any) {}})
	c.Initialize(s, false)
	return s, c, store
}
func foundationReplyPrompt(s *Conversation, limit int64) Prompt {
	return s.WithReply(WithReplyBudget(context.Background(), func(string) (int64, error) { return limit, nil }), NewPrompt("Invented question", nil))
}
func foundationReplyUpdate(t *testing.T, s *Conversation, c *TranscriptCapture, text string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]string{"type": "text", "text": text}})
	if err != nil {
		t.Fatal(err)
	}
	logged := c.RecordUpdateLogged(s, raw, true)
	(&Handler{}).agentMessage(s, raw, logged)
}
func TestFoundationReplyAfterLastToolAndRequestFence(t *testing.T) {
	s, c, _ := foundationReplyFixture(t)
	p := foundationReplyPrompt(s, 1<<20)
	s.StartTurn(&p)
	c.RecordPrompt(s, &p)
	for i := 0; i < 32; i++ {
		foundationReplyUpdate(t, s, c, strings.Repeat("narration", 8192))
	}
	c.RecordUpdateLogged(s, json.RawMessage(`{"sessionUpdate":"tool_call","toolCallId":"invented-tool","title":"A tool"}`), true)
	(&Handler{}).toolCall(s)
	foundationReplyUpdate(t, s, c, " \tComplete α😀 concealed <&>")
	foundationReplyUpdate(t, s, c, " final reply\n\t ")
	c.CommitTurn(s, map[string]any{})
	p.Resolve(End{StopReason: "end_turn"})
	next := foundationReplyPrompt(s, 1<<20)
	s.StartTurn(&next)
	c.RecordPrompt(s, &next)
	foundationReplyUpdate(t, s, c, "Other request answer")
	c.CommitTurn(s, map[string]any{})
	next.Resolve(End{StopReason: "end_turn"})
	got, end, done := p.Wait(context.Background())
	if !done || end.Err != nil || got != "Complete α😀 concealed <&> final reply" {
		t.Fatal(got, end, done)
	}
	got, end, done = next.Wait(context.Background())
	if !done || end.Err != nil || got != "Other request answer" {
		t.Fatal(got, end, done)
	}
	if p.reply.words.Cap() != 0 || next.reply.words.Cap() != 0 {
		t.Fatal("whole-turn builder retained")
	}
}
func TestFoundationReplyExistingJSONBoundBeforeMaterialization(t *testing.T) {
	s, c, _ := foundationReplyFixture(t)
	p := foundationReplyPrompt(s, 1024)
	s.StartTurn(&p)
	c.RecordPrompt(s, &p)
	foundationReplyUpdate(t, s, c, strings.Repeat("<", 300))
	c.CommitTurn(s, map[string]any{})
	p.Resolve(End{StopReason: "end_turn"})
	got, end, done := p.Wait(context.Background())
	if !done || end.Err == nil || got != "" {
		t.Fatal("escaped result exceeded envelope", len(got), end, done)
	}
	if p.reply.words.Cap() != 0 {
		t.Fatal("builder retained")
	}
}
func TestFoundationReplyEmptyFailureCancelAndIdentity(t *testing.T) {
	for _, failure := range []error{nil, errors.New("invented failure"), context.Canceled} {
		t.Run("completion", func(t *testing.T) {
			s, c, _ := foundationReplyFixture(t)
			p := foundationReplyPrompt(s, 1024)
			s.StartTurn(&p)
			c.RecordPrompt(s, &p)
			p.Resolve(End{Err: failure})
			got, end, done := p.Wait(context.Background())
			if !done || got != "" || !errors.Is(end.Err, failure) {
				t.Fatal(got, end, done)
			}
		})
	}
	s, _, _ := foundationReplyFixture(t)
	p := foundationReplyPrompt(s, 1024)
	r := p.reply.stored
	r.append(&foundationReplyReference{MessageKey: foundation.MessageKey{ChatID: "other-chat", Seq: 1}, session: r.session, generation: r.generation, turn: r.turn, end: 1})
	if r.err == nil {
		t.Fatal("cross-chat reply accepted")
	}
}
func TestFoundationReplyJSONCounterMatchesMarshal(t *testing.T) {
	for _, text := range []string{"", "α😀", "<>&\u2028\u2029", "\x00\b\f\n\r\t\"\\"} {
		raw, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		n, err := JSONStringContentBytes(text, 1<<20)
		if err != nil || n != int64(len(raw)-2) {
			t.Fatal(n, string(raw), err)
		}
	}
}
func TestFoundationSentEventKeepsCanonicalNumberWithoutPromptBody(t *testing.T) {
	s, _, _ := foundationReplyFixture(t)
	original := map[string]any{"sessionId": s.ID(), "text": strings.Repeat("invented prompt", 100000), "kind": "asked"}
	var got map[string]any
	EmitChat(func(name string, value any) {
		if name != EventSent {
			t.Fatal(name)
		}
		got = value.(map[string]any)
	}, s, EventSent, original)
	if got["n"] != uint64(1) || got["stored"] != true || got["text"] != nil {
		t.Fatal("stored prompt event was not compact and numbered")
	}
	events := eventsOf(t, s, 0)
	if len(events.Events) != 1 || events.Head != 1 || len(events.Events[0].Data) > 128 {
		t.Fatal("prompt body retained")
	}
	if original["text"] == nil {
		t.Fatal("caller event changed")
	}
}
func TestFoundationToolTypedFieldsAndPictureCapture(t *testing.T) {
	s, c, store := foundationReplyFixture(t)
	large := strings.Repeat("invented field α", 100000)
	field, _ := json.Marshal(large)
	raw, err := json.Marshal(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "invented-tool", "title": "Invented tool", "rawInput": json.RawMessage(field), "rawOutput": json.RawMessage(field), "_meta": json.RawMessage(field), "content": []any{map[string]any{"type": "content", "content": map[string]any{"type": "image", "mimeType": "image/png", "data": "aW52ZW50ZWQgcGljdHVyZSBieXRlcw=="}}}})
	if err != nil {
		t.Fatal(err)
	}
	c.RecordUpdateLogged(s, raw, true)
	page, err := store.ReadMessages(context.Background(), s.ID(), 0, 64)
	if err != nil || len(page.Messages) != 1 {
		t.Fatal("tool message absent", err)
	}
	key := foundation.MessageKey{ChatID: s.ID(), Seq: page.Messages[0].Seq}
	for _, kind := range []string{"tool_input", "tool_output", "structured_metadata"} {
		var text strings.Builder
		if err = store.WriteText(context.Background(), key, kind, &text); err != nil || text.String() != string(field) {
			t.Fatal("typed field incomplete", kind, err)
		}
	}
	pictures, err := store.Pictures(context.Background(), key, -1)
	if err != nil || len(pictures) != 1 {
		t.Fatal("picture reference absent", err)
	}
	if strings.Contains(page.Messages[0].Text, "aW52ZW50ZWQ") || strings.Contains(string(page.Messages[0].Metadata), "aW52ZW50ZWQ") {
		t.Fatal("picture retained in text metadata")
	}
}
func TestFoundationLargeLiveCaptureKeepsReplyReferences(t *testing.T) {
	s, c, store := foundationReplyFixture(t)
	p := foundationReplyPrompt(s, 1<<20)
	s.StartTurn(&p)
	c.RecordPrompt(s, &p)
	chunk := strings.Repeat("invented answer ", 4096)
	for i := 0; i < 256; i++ {
		foundationReplyUpdate(t, s, c, chunk)
	}
	c.CommitTurn(s, map[string]any{})
	p.Resolve(End{StopReason: "end_turn"})
	if p.reply.words.Cap() != 0 {
		t.Fatal("large answer retained a whole-turn builder")
	}
	page, err := store.ReadMessages(context.Background(), s.ID(), 0, 64)
	if err != nil || len(page.Messages) != 2 || page.Messages[1].TextBytes != int64(256*len(chunk)) {
		t.Fatal("large answer was truncated", err)
	}
	got, end, done := p.Wait(context.Background())
	if !done || end.Err == nil || got != "" {
		t.Fatal("oversized explicit reply materialized", len(got), end, done)
	}
	if p.reply.words.Cap() != 0 {
		t.Fatal("Wait retained a whole-turn builder")
	}
}

func TestFoundationUsageUpdateEmitsUsagePayload(t *testing.T) {
	s, c, _ := foundationReplyFixture(t)
	var emitted []struct {
		name    string
		payload string
	}
	h := NewHandler(HandlerHost{
		RedactContexts:           func(text string) string { return text },
		VisibleConversationText:  func(text string) string { return text },
		SubagentUpdate:           func(string, json.RawMessage) bool { return false },
		LookupConversation:       func(string) *Conversation { return s },
		ReplayBoundary:           func(*Conversation, string) {},
		RecordConversationUpdate: c.RecordUpdateLogged,
		LogUpdate:                func(string, json.RawMessage) {},
		Journal:                  func(string, string) {},
		Emit: func(name string, value any) {
			raw, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			emitted = append(emitted, struct {
				name    string
				payload string
			}{name: name, payload: string(raw)})
		},
		ReplayBatch: 200,
		ProductName: "Dinah",
	})
	h.Notify("session/update", json.RawMessage(`{"sessionId":"stable-chat","update":{"sessionUpdate":"usage_update","used":4200,"size":200000,"cost":{"amount":0.25,"currency":"USD"}}}`))

	if len(emitted) != 1 || emitted[0].name != EventUpdate {
		t.Fatalf("emitted = %+v, want 1 %s event", emitted, EventUpdate)
	}
	got := emitted[0].payload
	if strings.Contains(got, `"foundation_changed"`) {
		t.Fatalf("usage_update was swallowed into foundation_changed: %s", got)
	}
	for _, want := range []string{
		`"sessionUpdate":"usage_update"`,
		`"used":4200`,
		`"size":200000`,
		`"windowKnown":true`,
		`"cost":{"amount":0.25,"currency":"USD"}`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("emitted payload %s missing %s", got, want)
		}
	}
}
