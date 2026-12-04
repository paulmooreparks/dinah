package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"studio/internal/foundation"
)

func presentationFixture(t *testing.T) (*App, foundation.Chat) {
	t.Helper()
	ctx, root := context.Background(), t.TempDir()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	stop, err := store.StartDisplayProjection(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	chat, err := store.CreateChat(ctx, foundation.Chat{ID: "presentation", Workspace: t.TempDir(), Title: "Invented presentation"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AttachSession(ctx, foundation.ProviderSession{ID: "presentation-session", ChatID: chat.ID, Provider: "codex", NativeID: "invented-native"}); err != nil {
		t.Fatal(err)
	}
	return &App{foundation: store}, chat
}

func TestFoundationProjectedPromptTokens(t *testing.T) {
	a, chat := presentationFixture(t)
	body := strings.Repeat("Invented prompt. ", 2000)
	key, err := a.foundation.AppendMessage(t.Context(), foundation.MessageInput{ChatID: chat.ID, SessionID: "presentation-session", EventID: "recall", Role: "you", Text: strings.NewReader(body)})
	if err != nil {
		t.Fatal(err)
	}
	refs, err := a.ReadChatDisplayPrompts(chat.ID, "", false)
	if err != nil || len(refs) != 1 {
		t.Fatal(refs, err)
	}
	var source foundationProjectedSource
	if err = foundationDecode(refs[0].Seq, &source); err != nil || source.Chat != chat.ID || source.Seq != key.Seq || !source.Raw {
		t.Fatal(source, err)
	}
	part, err := a.ReadChatDisplayText(foundationTextRequest{ChatID: chat.ID, Source: refs[0].Seq, Offset: "0"})
	if err != nil || !part.Done || part.Text != body {
		t.Fatal("prompt token lost complete text", err)
	}
	if _, err = a.ReadChatDisplayText(foundationTextRequest{ChatID: "unrelated", Source: refs[0].Seq, Offset: "0"}); err == nil {
		t.Fatal("prompt read escaped destination")
	}
}

func TestFoundationStandaloneProjectionIsNotReidentified(t *testing.T) {
	a, chat := presentationFixture(t)
	for i := 0; i < 2; i++ {
		_, err := a.foundation.AppendMessage(t.Context(), foundation.MessageInput{ChatID: chat.ID, SessionID: "presentation-session", EventID: fmt.Sprint(i), Role: "thought", Metadata: json.RawMessage(`{"nativeTurn":"turn","nativeItem":"item","operation":"append"}`), Text: strings.NewReader("Same invented text")})
		if err != nil {
			t.Fatal(err)
		}
	}
	page, err := a.ReadChatDisplay(chat.ID)
	if err != nil || len(page.Messages) != 2 {
		t.Fatal(page, err)
	}
	for _, row := range page.Messages {
		if !row.IsolatedItem || row.TurnID != "" || row.ItemID != "" {
			t.Fatal("unattributed fallback regained a merge identity", row)
		}
	}
	if page.Messages[0].Seq == page.Messages[1].Seq {
		t.Fatal("standalone keys collided")
	}
}

func TestFoundationToolPresentationStoredFacts(t *testing.T) {
	a, chat := presentationFixture(t)
	ctx := context.Background()
	for i, input := range []struct{ role, body, id, meta, command string }{
		{"thought", "First thought fragment. Second fragment.", "", `{"hostTurn":18446744073709551615}`, ""},
		{"tool", "Invented file lookup\nStatus: pending", "call-one", `{"hostTurn":18446744073709551615}`, `{"command":"invented command"}`},
		{"tool", "\nStatus: completed\n\nResult text\nStatus: failed", "call-one", `{"hostTurn":18446744073709551615}`, ""},
		{"tool", "Applet lookup\nStatus: failed\n\nInvented failure", "call-two", `{"hostTurn":0}`, ""},
	} {
		content := map[string]io.Reader{}
		if input.id != "" {
			content["tool_id"] = strings.NewReader(input.id)
		}
		if input.command != "" {
			content["tool_input"] = strings.NewReader(input.command)
		}
		_, err := a.foundation.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "presentation-session", EventID: fmt.Sprint(i), Role: input.role, Kind: "provider-update", Metadata: json.RawMessage(input.meta), Text: strings.NewReader(input.body), Content: content})
		if err != nil {
			t.Fatal(err)
		}
	}
	page, err := a.ReadChatDisplay(chat.ID)
	if err != nil || len(page.Messages) != 3 {
		t.Fatalf("page: %v, rows %d", err, len(page.Messages))
	}
	for i, row := range page.Messages {
		if row.ProviderSessionID != "presentation-session" {
			t.Fatal("attachment identity missing")
		}
		if i < 2 && row.HostTurn != "18446744073709551615" {
			t.Fatal("turn identity lost integer precision")
		}
	}
	last, failed := page.Messages[1], page.Messages[2]
	if last.ToolCallID != "call-one" {
		t.Fatal("call identity not preserved")
	}
	if last.ToolTitle != "Invented file lookup" || last.ToolCommand != "invented command" {
		t.Fatal("initial tool facts missing from updated item", last)
	}
	if last.ToolStatus != "completed" || last.Text != "Result text\nStatus: failed" {
		t.Fatal("result content was mistaken for header status", last)
	}
	if failed.ToolStatus != "failed" || failed.HostTurn != "0" {
		t.Fatal("failure or explicit zero turn lost", failed)
	}
	if page.Messages[0].Text != "First thought fragment. Second fragment." || page.Messages[0].ToolCallID != "" {
		t.Fatal("thought content changed")
	}
}

func TestFoundationToolPresentationPartialAndOversizedIdentity(t *testing.T) {
	a, chat := presentationFixture(t)
	ctx := context.Background()
	for i, id := range []string{"", strings.Repeat("a", foundation.MetadataBytes), strings.Repeat("b", foundation.MetadataBytes+1)} {
		_, err := a.foundation.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "presentation-session", EventID: fmt.Sprint(i), Role: "tool", Text: strings.NewReader("\nStatus: completed\n\nFirst visible update"), Content: map[string]io.Reader{"tool_id": strings.NewReader(id)}})
		if err != nil {
			t.Fatal(err)
		}
	}
	page, err := a.ReadChatDisplay(chat.ID)
	if err != nil || len(page.Messages) != 3 {
		t.Fatalf("page: %v, rows %d", err, len(page.Messages))
	}
	for i, row := range page.Messages {
		if row.HostTurn != "" {
			t.Fatal("absent turn fabricated")
		}
		if row.ToolStatus != "completed" {
			t.Fatal("first visible update lost status")
		}
		if i != 1 && row.ToolCallID != "" {
			t.Fatal("absent or oversized identity fabricated/truncated")
		}
		if i == 1 && len(row.ToolCallID) != foundation.MetadataBytes {
			t.Fatal("bounded identity lost")
		}
	}
	key, _, err := a.foundation.StartMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "presentation-session", EventID: "partial-typed", Role: "tool"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.foundation.AppendToMessage(ctx, key, "tool_id", strings.NewReader("partial-call")); err != nil {
		t.Fatal(err)
	}
	page, err = a.ReadChatDisplay(chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if page.Messages[len(page.Messages)-1].ToolCallID != "" {
		t.Fatal("unfinished typed identity admitted")
	}
}

func TestFoundationOrdinaryPresentationText(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		ordinary   bool
	}{
		{"streamed-markdown", "# Invented heading\n\n" + strings.Repeat("**bold** ", 700), true},
		{"ascii-boundary", strings.Repeat("a", 16384), true},
		{"ascii-over", strings.Repeat("a", 16385), false},
		{"cjk-boundary", strings.Repeat("語", 16384), true},
		{"cjk-over", strings.Repeat("語", 16385), false},
		{"astral-boundary", strings.Repeat("🌿", 8192), true},
		{"astral-over", strings.Repeat("🌿", 8193), false},
		{"giant", strings.Repeat("invented ", 150000), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, chat := presentationFixture(t)
			ctx := context.Background()
			key, _, err := a.foundation.StartMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "presentation-session", EventID: "stream", Role: "agent"})
			if err != nil {
				t.Fatal(err)
			}
			// The first committed provider fragment is smaller than a preview.
			first := 0
			for at := range tc.text {
				if at > 8 {
					first = at
					break
				}
			}
			for _, part := range []string{tc.text[:first], tc.text[first:]} {
				if err := a.foundation.AppendToMessage(ctx, key, "text", strings.NewReader(part)); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.foundation.CompleteMessage(ctx, key); err != nil {
				t.Fatal(err)
			}
			page, err := a.ReadChatDisplay(chat.ID)
			if err != nil || len(page.Messages) != 1 {
				t.Fatalf("display: %v, rows %d", err, len(page.Messages))
			}
			m := page.Messages[0]
			if m.Provider != "codex" {
				t.Fatalf("provider = %q", m.Provider)
			}
			if tc.ordinary {
				if m.Text != tc.text || m.TextSource != nil {
					t.Fatal("ordinary message lost its complete Markdown source")
				}
			} else if m.TextSource == nil || len(m.Text) > 2048 {
				t.Fatal("large message escaped preview/range bounds")
			}
		})
	}
}

func TestFoundationOrdinaryPresentationPageBudget(t *testing.T) {
	a, chat := presentationFixture(t)
	ctx := context.Background()
	text := strings.Repeat("\"\n", 8000) // JSON escaping makes the encoded budget bind first.
	for i := 0; i < 70; i++ {
		_, err := a.foundation.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "presentation-session", EventID: fmt.Sprint(i), Role: "agent", Text: strings.NewReader(text)})
		if err != nil {
			t.Fatal(err)
		}
	}
	page, err := a.ReadChatDisplay(chat.ID)
	seen := map[string]bool{}
	for count := 0; ; count++ {
		if err != nil {
			t.Fatal(err)
		}
		if count > 70 || len(page.Messages) == 0 || len(page.Messages) > 64 {
			t.Fatal("invalid page progress")
		}
		encoded, err := json.Marshal(page)
		if err != nil || len(encoded) > 256<<10 {
			t.Fatalf("page exceeds byte budget: %d %v", len(encoded), err)
		}
		for _, m := range page.Messages {
			if seen[m.Seq] || m.Text != text || m.TextSource != nil {
				t.Fatal("duplicate or incomplete ordinary row", m.Seq)
			}
			seen[m.Seq] = true
		}
		if !page.HasBefore {
			break
		}
		page, err = a.ReadChatDisplayBefore(chat.ID, page.Before)
	}
	if len(seen) != 70 {
		t.Fatalf("received %d rows", len(seen))
	}
}

func TestFoundationOrdinaryPresentationFenceAndProvider(t *testing.T) {
	a, chat := presentationFixture(t)
	ctx := context.Background()
	key, _, err := a.foundation.StartMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "presentation-session", EventID: "active", Role: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("first ", 500)
	if err := a.foundation.AppendToMessage(ctx, key, "text", strings.NewReader(text)); err != nil {
		t.Fatal(err)
	}
	page, err := a.foundation.ReadMessages(ctx, chat.ID, 0, 64)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.foundation.AppendToMessage(ctx, key, "text", strings.NewReader(" later append")); err != nil {
		t.Fatal(err)
	}
	got, err := a.foundationOrdinaryText(page.Messages[0])
	if err != nil || got != text {
		t.Fatalf("widened metadata fence: %v", err)
	}
	_, err = a.foundation.Switch(ctx, foundation.SwitchRequest{ChatID: chat.ID, Provider: "claude"}, foundation.SwitchHost{
		EndTurn: func(context.Context, foundation.Chat, bool) (func(), error) { return func() {}, nil },
		WriteExport: func(ctx context.Context, c foundation.Chat, through int64, w io.Writer) error {
			return a.foundation.WriteMarkdown(ctx, c.ID, through, w)
		},
		Allocate: func(context.Context, foundation.SwitchTarget) (foundation.ProviderSession, error) {
			return foundation.ProviderSession{ID: "second-session", ChatID: chat.ID, Provider: "claude", NativeID: "second-native"}, nil
		},
		Activated: func(foundation.SwitchAttachment) {},
		Send: func(context.Context, foundation.SwitchDelivery) (foundation.SwitchSendStatus, error) {
			return foundation.SwitchSendAccepted, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	display, err := a.ReadChatDisplay(chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if display.Messages[0].Provider != "codex" {
		t.Fatal("historical provider replaced by current provider")
	}
}
