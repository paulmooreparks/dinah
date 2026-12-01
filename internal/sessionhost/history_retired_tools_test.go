package sessionhost

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestRetiredToolVisibleParityAcrossEviction(t *testing.T) {
	for _, snapshot := range []bool{false, true} {
		for _, large := range []bool{false, true} {
			name := map[bool]string{false: "claude-merged", true: "codex-snapshot"}[snapshot] + "/" + map[bool]string{false: "redacted", true: "shortened"}[large]
			t.Run(name, func(t *testing.T) {
				var rows [2][]ConversationMessage
				for variant := range 2 {
					s, capture, mu, dir := idleHistoryFixture(t)
					visible := func(s string) string { return strings.ReplaceAll(s, "private-token", "[redacted]") }
					payload := "before private-token after"
					if large {
						payload = strings.Repeat("invented output ", 4000)
					}
					record := func(initial bool, status, title, text string) {
						mu.Lock()
						defer mu.Unlock()
						if snapshot {
							s.history.RecordSnapshotToolLocked(false, s.ID(), "call", initial || terminalToolStatus(status), visible(title), status, []string{text}, false, visible)
						} else {
							s.history.RecordToolLocked(false, s.ID(), "call", initial, visible(title), status, []string{visible(text)}, false)
						}
					}
					record(true, "in_progress", "Original tool", payload)
					record(false, "completed", "Original tool", payload)
					capture.CommitTurn(s, map[string]any{"sessionId": s.ID()})
					mu.Lock()
					if len(s.history.tools[s.history.saved]) != 0 || len(s.history.retiredTools) != 1 {
						t.Fatal("finished payload did not retire")
					}
					mu.Unlock()
					if variant == 1 {
						if !s.ReleaseIdleHistory(expireHistory(t, s, mu)) {
							t.Fatal("ordinary finished chat was held")
						}
						release, err := s.AcquireHistory()
						if err != nil {
							t.Fatal(err)
						}
						release()
					}
					record(false, "", "Changed tool", " late private-token delta")
					record(false, "completed", "Changed tool", "corrected private-token result")
					capture.CommitTurn(s, map[string]any{"sessionId": s.ID()})
					mu.Lock()
					if s.history.lateToolUpdates != 2 {
						t.Fatalf("late diagnostic count=%d", s.history.lateToolUpdates)
					}
					mu.Unlock()
					tr, err := ReadTranscript(dir, s.ID())
					if err != nil {
						t.Fatal(err)
					}
					rows[variant] = tr.Messages
					for _, m := range tr.Messages {
						if strings.Contains(m.Text, "private-token") {
							t.Fatal("retired correction disclosed redacted text")
						}
					}
				}
				if !reflect.DeepEqual(rows[0], rows[1]) {
					t.Fatal("eviction changed visible late-tool correction or persisted layout")
				}
			})
		}
	}
}

func TestToolLayoutIsAddedAndCopiesIndependently(t *testing.T) {
	m := ConversationMessage{Role: "tool", Text: "unchanged visible text", ToolLayout: &ToolLayout{Version: 1, BodyEnd: 22, HasContent: true, ContentParts: 1}}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	// This is the pre-extension reader's message shape. Its unknown-field
	// behavior is also received against the actual previous build separately.
	var old struct{ Role, Text, Provider, SessionID string }
	if err = json.Unmarshal(b, &old); err != nil || old.Text != m.Text || old.Role != m.Role {
		t.Fatal("old reader changed existing fields")
	}
	copied := copyMessages([]ConversationMessage{m})
	copied[0].ToolLayout.BodyEnd = 0
	if m.ToolLayout.BodyEnd != 22 {
		t.Fatal("copied layout aliases mutable metadata")
	}
	var without map[string]json.RawMessage
	if err = json.Unmarshal(b, &without); err != nil {
		t.Fatal(err)
	}
	delete(without, "toolLayout")
	legacy, err := json.Marshal(without)
	if err != nil {
		t.Fatal(err)
	}
	var loaded ConversationMessage
	if err = json.Unmarshal(legacy, &loaded); err != nil || loaded.Text != m.Text || loaded.ToolLayout != nil {
		t.Fatal("new reader misread a legacy row")
	}
	tr := &Transcript{SessionID: "legacy", Messages: []ConversationMessage{loaded}}
	addLegacyToolLayouts(tr)
	if tr.Messages[0].Text != m.Text || !validToolLayout(tr.Messages[0]) {
		t.Fatal("next-save metadata changed legacy text")
	}
	var streamed bytes.Buffer
	if err = writeTranscriptJSON(&streamed, tr); err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(tr)
	if err != nil || !bytes.Equal(streamed.Bytes(), want) {
		t.Fatal("metadata changed streamed JSON parity")
	}
}
