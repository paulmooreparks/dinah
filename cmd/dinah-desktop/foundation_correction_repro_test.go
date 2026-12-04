package main

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"studio/internal/acp"
	"studio/internal/sessionhost"
)

// This regression uses the adapter's append/snapshot envelope and the production
// capture and display reader. It contains only invented text.
func TestFoundationSummaryCorrectionDisplayedOnce(t *testing.T) {
	for _, identified := range []bool{false, true} {
		name := "unidentified-fragments"
		if identified {
			name = "codex-identified-snapshot"
		}
		t.Run(name, func(t *testing.T) {
			a, chat := presentationFixture(t)
			s := sessionhost.NewConversation(sessionhost.Identity{ID: chat.ID, NativeID: "invented-native", ProviderSessionID: "presentation-session", Provider: "codex", Cwd: chat.Workspace}, sessionhost.InitialActivity{Open: true}, false, true)
			capture := sessionhost.NewTranscriptCapture(&sync.Mutex{}, sessionhost.TranscriptCaptureHost{
				Foundation:  &sessionhost.FoundationCapture{Store: a.foundation},
				VisibleText: func(s string) string { return s }, RedactText: func(s string) string { return s },
				Log: func(string, string, string, ...any) {}, Emit: func(string, any) {},
			})
			capture.Initialize(s, false)
			update := func(mode, text string) {
				u := map[string]any{"sessionUpdate": "agent_thought_chunk", "content": map[string]string{"type": "text", "text": text}}
				if identified {
					u["turnId"], u["itemId"], u["contentMode"] = "invented-turn", "invented-item", mode
				}
				capture.RecordUpdate(s, acp.Raw(u))
			}
			update("append", "**Invented ")
			update("append", "startup check**")
			if identified {
				update("snapshot", "**Invented startup check**")
			}
			capture.CommitTurn(s, map[string]any{})
			page, err := a.ReadChatDisplay(chat.ID)
			if err != nil {
				t.Fatal(err)
			}
			var text strings.Builder
			for _, row := range page.Messages {
				if row.Role == "thought" {
					text.WriteString(row.Text)
				}
			}
			if text.String() != "**Invented startup check**" {
				rows, _ := json.Marshal(page.Messages)
				t.Fatalf("summary displayed more than once: %q; rows=%s", text.String(), rows)
			}
		})
	}
}

func TestFoundationSummaryItemsRemainSeparateAcrossHostTurns(t *testing.T) {
	a, chat := presentationFixture(t)
	s := sessionhost.NewConversation(sessionhost.Identity{ID: chat.ID, NativeID: "invented-native", ProviderSessionID: "presentation-session", Provider: "codex", Cwd: chat.Workspace}, sessionhost.InitialActivity{Open: true}, false, true)
	capture := sessionhost.NewTranscriptCapture(&sync.Mutex{}, sessionhost.TranscriptCaptureHost{Foundation: &sessionhost.FoundationCapture{Store: a.foundation}, VisibleText: func(s string) string { return s }, RedactText: func(s string) string { return s }, Log: func(string, string, string, ...any) {}, Emit: func(string, any) {}})
	capture.Initialize(s, false)
	for turn := 0; turn < 2; turn++ {
		prompt := sessionhost.NewPrompt("Invented repeated turn", nil)
		s.StartTurn(&prompt)
		capture.RecordPrompt(s, &prompt)
		for _, part := range []struct{ item, mode, text string }{{"same", "append", "Same"}, {"other", "append", "Same"}, {"same", "snapshot", "Same with new text"}, {"same", "snapshot", "Revised final text"}, {"other", "snapshot", "Same"}} {
			capture.RecordUpdate(s, acp.Raw(map[string]any{"sessionUpdate": "agent_thought_chunk", "turnId": "reused-native-turn", "itemId": part.item, "contentMode": part.mode, "content": map[string]string{"type": "text", "text": part.text}}))
		}
		capture.CommitTurn(s, map[string]any{})
	}
	page, err := a.ReadChatDisplay(chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	count := 0
	for _, row := range page.Messages {
		if row.Role != "thought" {
			continue
		}
		count++
		key := row.TurnID + row.ItemID
		if seen[key] {
			t.Fatal("host-turn identity collided", key)
		}
		seen[key] = true
		if row.Text != "Same" && row.Text != "Revised final text" {
			t.Fatal("revised snapshot lost", row)
		}
	}
	if count != 4 {
		t.Fatal("distinct items or turns merged", count)
	}
}
