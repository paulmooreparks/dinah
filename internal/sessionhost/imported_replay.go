package sessionhost

import (
	"context"
	"encoding/json"
	"strings"
	"studio/internal/foundation"
)

type importedReplayCapture struct {
	chunk  strings.Builder
	target *foundation.ImportedReplay
	rows   []foundation.ReplayText
	size   int
}

func (s *Conversation) captureImportedReplay(native string, raw json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.importedReplay
	if c == nil {
		return
	}
	// Every notification is considered before live-only filtering. A tool,
	// compaction, picture in the stream, or structured message requires its own
	// verified projection. Only ordinary alternating text chunks are supported.
	if native != s.identity.NativeID || len(raw) > foundation.ReplayByteLimit {
		s.importedReplay = nil
		return
	}
	var u map[string]json.RawMessage
	var kind string
	var content map[string]json.RawMessage
	var typ, body string
	if json.Unmarshal(raw, &u) != nil || len(u) != 2 || json.Unmarshal(u["sessionUpdate"], &kind) != nil || json.Unmarshal(u["content"], &content) != nil || len(content) != 2 || json.Unmarshal(content["type"], &typ) != nil || typ != "text" || json.Unmarshal(content["text"], &body) != nil || body == "" {
		s.importedReplay = nil
		return
	}
	role := "you"
	switch kind {
	case "agent_message_chunk":
		role = "agent"
	case "user_message_chunk":
	default:
		s.importedReplay = nil
		return
	}
	c.size += len(body)
	if c.size > foundation.ReplayByteLimit {
		s.importedReplay = nil
		return
	}
	if n := len(c.rows); n > 0 && c.rows[n-1].Role == role {
		c.chunk.WriteString(body)
		return
	}
	if len(c.rows) >= foundation.ReplayRowLimit {
		s.importedReplay = nil
		return
	}
	if n := len(c.rows); n > 0 {
		c.rows[n-1].Text = c.chunk.String()
		c.chunk.Reset()
	}
	c.chunk.WriteString(body)
	c.rows = append(c.rows, foundation.ReplayText{Role: role})
}

func (c *TranscriptCapture) finishImportedReplay(s *Conversation, success bool) {
	s.mu.Lock()
	replay := s.importedReplay
	s.importedReplay = nil
	s.mu.Unlock()
	if !success || replay == nil {
		return
	}
	if n := len(replay.rows); n > 0 {
		replay.rows[n-1].Text = replay.chunk.String()
	}
	// Validate complete rows so a hidden host marker split across two chunks is also detected.
	for _, row := range replay.rows {
		if c.host.VisibleText(row.Text) != row.Text {
			return
		}
	}
	committed, err := c.host.Foundation.Store.CompleteImportedReplay(context.Background(), replay.target, replay.rows)
	c.freshError(s, err)
	if committed {
		// Synchronous projection may have no pending work for the worker to announce.
		AppendChat(s, EventUpdate, map[string]any{"sessionId": s.ID(), "update": map[string]string{"sessionUpdate": "foundation_changed"}}).Emit(c.host.Emit)
	}
}
