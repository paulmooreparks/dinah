package sessionhost

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"studio/internal/acp"
	"studio/internal/foundation"
	"studio/internal/providers"
)

//go:embed foundation_capture.go
var FoundationCaptureSource []byte

// FoundationCapture is the fresh-profile sink behind the existing adapters.
// It retains only an active row key per chat, never completed transcript text.
type FoundationCapture struct {
	Store  *foundation.Store
	Emit   func(string, any)
	mu     sync.Mutex
	active map[string]foundationActive
}

// Publish the same microsecond instant the directory persists for a new row.
func (f *FoundationCapture) startMessage(s *Conversation, input foundation.MessageInput) (foundation.MessageKey, bool, error) {
	input.Time = time.Now().UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
	key, existing, err := f.Store.StartMessage(context.Background(), input)
	if err == nil && !existing {
		f.publishActivity(s, input.Time)
	}
	return key, existing, err
}

func (f *FoundationCapture) appendMessage(s *Conversation, input foundation.MessageInput) (foundation.MessageKey, error) {
	input.Time = time.Now().UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
	key, err := f.Store.AppendMessage(context.Background(), input)
	if err == nil {
		f.publishActivity(s, input.Time)
	}
	return key, err
}

func (f *FoundationCapture) publishActivity(s *Conversation, at string) {
	if s.AdvanceActivity(at) && f.Emit != nil {
		EmitSession(f.Emit, s)
	}
}

func (f *FoundationCapture) prompt(s *Conversation, p *Prompt, visible func(string) string) (foundation.MessageKey, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.finishLocked(s); err != nil {
		return foundation.MessageKey{}, err
	}
	if len(p.Delivered()) > 0 {
		for _, m := range p.Delivered() {
			m.Text = visible(m.Text)
			if err := f.recordLocked(s, m); err != nil {
				return foundation.MessageKey{}, err
			}
		}
		return foundation.MessageKey{}, nil
	}
	readers := []io.Reader{}
	pictures := []acp.ContentBlock{}
	for _, b := range p.Blocks() {
		if b.Type == "text" {
			if len(readers) > 0 {
				readers = append(readers, strings.NewReader("\n\n"))
			}
			readers = append(readers, strings.NewReader(visible(b.Text)))
		} else if b.Type == "resource" && b.Resource != nil && b.Resource.Blob == "" {
			if len(readers) > 0 {
				readers = append(readers, strings.NewReader("\n\n"))
			}
			readers = append(readers, strings.NewReader(b.Resource.URI), strings.NewReader("\n"), strings.NewReader(visible(b.Resource.Text)))
		} else if b.Type == "image" {
			pictures = append(pictures, b)
		}
	}
	if len(readers) == 0 {
		readers = append(readers, strings.NewReader(visible(p.Text())))
	}
	var metadata []byte
	if p.LedgerID() != 0 {
		state := "delivered"
		if p.Late() {
			state = "sent"
		} else if providers.For(normalizeProvider(s.Provider())).SteerAccepted {
			state = "accepted"
		}
		metadata, _ = json.Marshal(map[string]string{"steerId": strconv.FormatInt(p.SteerID(), 10), "steerState": state})
	}
	key, _, err := f.startMessage(s, foundation.MessageInput{ChatID: s.ID(), SessionID: s.ProviderSessionID(), EventID: foundation.NewID(), Role: "you", Metadata: metadata})
	if err != nil {
		return foundation.MessageKey{}, err
	}
	if err = f.Store.AppendToMessage(context.Background(), key, "text", io.MultiReader(readers...)); err != nil {
		return foundation.MessageKey{}, err
	}
	for _, picture := range pictures {
		if _, err = f.Store.AddPicture(context.Background(), key, picture.MimeType, base64.NewDecoder(base64.StdEncoding, strings.NewReader(picture.Data))); err != nil {
			return foundation.MessageKey{}, err
		}
	}
	return key, f.Store.CompleteMessage(context.Background(), key)
}

func (f *FoundationCapture) record(s *Conversation, m ConversationMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.finishLocked(s); err != nil {
		return err
	}
	return f.recordLocked(s, m)
}

func (f *FoundationCapture) recordLocked(s *Conversation, m ConversationMessage) error {
	var metadata []byte
	if m.Delivered != nil {
		d := *m.Delivered
		d.Prompt = ""
		var err error
		metadata, err = json.Marshal(map[string]any{"delivered": d})
		if err != nil {
			return err
		}
	}
	_, err := f.appendMessage(s, foundation.MessageInput{ChatID: s.ID(), SessionID: s.ProviderSessionID(), EventID: foundation.NewID(), Role: m.Role, Kind: m.Kind, Metadata: metadata, Text: strings.NewReader(m.Text)})
	return err
}
func (f *FoundationCapture) picture(s *Conversation, p acp.ContentBlock) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.active[s.ID()]
	if !ok {
		key, _, err := f.startMessage(s, foundation.MessageInput{ChatID: s.ID(), SessionID: s.ProviderSessionID(), EventID: foundation.NewID(), Role: "agent"})
		if err != nil {
			return err
		}
		v = foundationActive{key: key, role: "agent"}
		if f.active == nil {
			f.active = map[string]foundationActive{}
		}
		f.active[s.ID()] = v
	}
	_, err := f.Store.AddPicture(context.Background(), v.key, p.MimeType, base64.NewDecoder(base64.StdEncoding, strings.NewReader(p.Data)))
	return err
}

type foundationActive struct {
	key            foundation.MessageKey
	identity, role string
	skip           bool
	turn           uint64
	replyBytes     int64
}

func (f *FoundationCapture) finish(s *Conversation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.finishLocked(s)
}
func (f *FoundationCapture) finishLocked(s *Conversation) error {
	v, ok := f.active[s.ID()]
	if !ok {
		return nil
	}
	delete(f.active, s.ID())
	if v.skip {
		return nil
	}
	return f.Store.CompleteMessage(context.Background(), v.key)
}
func (f *FoundationCapture) message(s *Conversation, role, text string, merge bool, refs ...*foundationReplyReference) error {
	return f.identifiedMessage(s, role, text, merge, acp.MessageIdentity{}, refs...)
}
func (f *FoundationCapture) identifiedMessage(s *Conversation, role, text string, merge bool, native acp.MessageIdentity, refs ...*foundationReplyReference) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, err := f.identifiedMessageLocked(s, role, text, merge, native, refs...)
	return err
}

func (f *FoundationCapture) identifiedMessageLocked(s *Conversation, role, text string, merge bool, native acp.MessageIdentity, refs ...*foundationReplyReference) (foundation.MessageKey, error) {
	if f.active == nil {
		f.active = map[string]foundationActive{}
	}
	v, ok := f.active[s.ID()]
	capturing, turn, generation := s.foundationReplyState()
	identity := ""
	if native.Identified() {
		encoded, _ := json.Marshal([]string{native.TurnID, native.ItemID})
		identity = string(encoded)
	}
	if !merge || !ok || v.role != role || v.turn != turn || v.identity != identity {
		if err := f.finishLocked(s); err != nil {
			return foundation.MessageKey{}, err
		}
		meta := map[string]any{"hostTurn": turn}
		if native.Identified() {
			meta["nativeTurn"], meta["nativeItem"], meta["operation"] = native.TurnID, native.ItemID, "append"
		}
		metadata, _ := json.Marshal(meta)
		key, _, err := f.startMessage(s, foundation.MessageInput{ChatID: s.ID(), SessionID: s.ProviderSessionID(), EventID: foundation.NewID(), Role: role, Metadata: metadata})
		if err != nil {
			return foundation.MessageKey{}, err
		}
		v = foundationActive{key: key, role: role, turn: turn, identity: identity}
		f.active[s.ID()] = v
	}
	if err := f.Store.AppendToMessage(context.Background(), v.key, "text", strings.NewReader(text)); err != nil {
		return foundation.MessageKey{}, err
	}
	if role == "agent" && capturing && len(refs) > 0 {
		ref := refs[0]
		raw := ref.raw
		ref.raw = ""
		if err := f.Store.AppendToMessage(context.Background(), v.key, "ask_reply", strings.NewReader(raw)); err != nil {
			return foundation.MessageKey{}, err
		}
		*ref = foundationReplyReference{MessageKey: v.key, session: s.ProviderSessionID(), generation: generation, turn: turn, start: v.replyBytes, end: v.replyBytes + int64(len(raw))}
		v.replyBytes = ref.end
		f.active[s.ID()] = v
	}
	if !merge {
		return v.key, f.finishLocked(s)
	}
	return v.key, nil
}
func (f *FoundationCapture) update(s *Conversation, raw json.RawMessage, visible func(string) string, refs ...*foundationReplyReference) error {
	if len(refs) > 0 {
		defer func() { refs[0].raw = "" }()
	}
	if s == nil || s.Replaying() {
		return nil
	}
	var u struct {
		acp.MessageIdentity
		Type    string          `json:"sessionUpdate"`
		Content json.RawMessage `json:"content"`
		ToolID  string          `json:"toolCallId"`
		Title   string          `json:"title"`
		Status  string          `json:"status"`
		Input   json.RawMessage `json:"rawInput"`
		Output  json.RawMessage `json:"rawOutput"`
		Meta    json.RawMessage `json:"_meta"`
	}
	if err := json.Unmarshal(raw, &u); err != nil {
		return err
	}
	switch u.Type {
	case "agent_message_chunk", "user_message_chunk", "agent_thought_chunk":
		var b acp.ContentBlock
		if err := json.Unmarshal(u.Content, &b); err != nil {
			return err
		}
		if b.Type != "text" {
			if b.Type == "image" {
				return f.picture(s, b)
			}
			return errors.New("unsupported fresh message content")
		}
		role := "agent"
		if u.Type == "user_message_chunk" {
			role = "you"
		}
		if u.Type == "agent_thought_chunk" {
			role = "thought"
		}
		text := visible(b.Text)
		if role == "agent" && len(refs) > 0 {
			refs[0].raw = b.Text
		}
		if !u.Identified() {
			if s.Replaying() {
				return errors.New("unidentified historical replay is unavailable for a fresh chat")
			}
			return f.message(s, role, text, true, refs...)
		}
		// Provider replay is never a source of stored history. A snapshot
		// is an attributed correction record, with its native message identity
		// retained as metadata. No content hash or text/order matching is used.
		if u.ContentMode == "snapshot" {
			f.mu.Lock()
			defer f.mu.Unlock()
			if err := f.finishLocked(s); err != nil {
				return err
			}
			capturing, turn, generation := s.foundationReplyState()
			meta, _ := json.Marshal(map[string]any{"nativeTurn": u.TurnID, "nativeItem": u.ItemID, "operation": "snapshot-correction", "hostTurn": turn})
			content := map[string]io.Reader{}
			if role == "agent" && capturing && len(refs) > 0 {
				content["ask_reply"] = strings.NewReader(b.Text)
			}
			key, err := f.appendMessage(s, foundation.MessageInput{ChatID: s.ID(), SessionID: s.ProviderSessionID(), EventID: foundation.NewID(), Role: role, Kind: "correction", Metadata: meta, Text: strings.NewReader(text), Content: content})
			if err == nil && len(content) > 0 {
				*refs[0] = foundationReplyReference{MessageKey: key, session: s.ProviderSessionID(), generation: generation, turn: turn, end: int64(len(b.Text))}
			}
			return err
		}
		return f.identifiedMessage(s, role, text, true, u.MessageIdentity, refs...)
	case "tool_call", "tool_call_update":
		f.mu.Lock()
		defer f.mu.Unlock()
		if err := f.finishLocked(s); err != nil {
			return err
		}

		return f.toolLocked(s, u.Type, u.Title, u.Status, u.ToolID, u.Content, u.Input, u.Output, u.Meta, visible)
	}
	return nil
}

// toolLocked keeps the existing ACP content projection and stores large native
// fields separately. Known picture blocks never enter a JSON/text payload.
func (f *FoundationCapture) toolLocked(s *Conversation, updateKind, title, status, id string, body, input, output, meta json.RawMessage, visible func(string) string) error {
	var rawParts []json.RawMessage
	if len(body) > 0 {
		if err := json.Unmarshal(body, &rawParts); err != nil {
			return err
		}
	}
	visibleTitle := visible(title)
	text := []io.Reader{strings.NewReader(visibleTitle)}
	headerBytes := len(visibleTitle) + 2
	if status != "" {
		text = append(text, strings.NewReader("\nStatus: "), strings.NewReader(status))
		headerBytes += len("\nStatus: ") + len(status)
	}
	var pictures []acp.ContentBlock
	unknown := []io.Reader{strings.NewReader("[")}
	unknownCount := 0
	for _, rawPart := range rawParts {
		var part struct {
			Type    string           `json:"type"`
			Content acp.ContentBlock `json:"content"`
			Path    string           `json:"path"`
			OldText *string          `json:"oldText"`
			NewText string           `json:"newText"`
		}
		if err := json.Unmarshal(rawPart, &part); err != nil {
			return err
		}
		switch {
		case part.Type == "diff":
			old := ""
			if part.OldText != nil {
				old = *part.OldText
			}
			text = append(text, strings.NewReader("\n\nFile: "), strings.NewReader(part.Path), strings.NewReader("\nPrevious text:\n"), strings.NewReader(visible(old)), strings.NewReader("\nUpdated text:\n"), strings.NewReader(visible(part.NewText)))
		case part.Type == "content" && part.Content.Type == "text":
			text = append(text, strings.NewReader("\n\n"), strings.NewReader(visible(part.Content.Text)))
		case part.Type == "content" && part.Content.Type == "resource" && part.Content.Resource != nil && part.Content.Resource.Blob == "":
			text = append(text, strings.NewReader("\n\n"), strings.NewReader(part.Content.Resource.URI), strings.NewReader("\n"), strings.NewReader(visible(part.Content.Resource.Text)))
		case part.Type == "content" && part.Content.Type == "image":
			pictures = append(pictures, part.Content)
		case part.Type == "content" && part.Content.Type == "resource" && part.Content.Resource != nil && strings.HasPrefix(part.Content.Resource.MimeType, "image/") && part.Content.Resource.Blob != "":
			pictures = append(pictures, acp.ContentBlock{Type: "image", Data: part.Content.Resource.Blob, MimeType: part.Content.Resource.MimeType})
		default:
			if unknownCount > 0 {
				unknown = append(unknown, strings.NewReader(","))
			}
			unknown = append(unknown, bytes.NewReader(rawPart))
			unknownCount++
		}
	}
	unknown = append(unknown, strings.NewReader("]"))
	_, turn, _ := s.foundationReplyState()
	mode := "append"
	if providers.For(s.Provider()).SnapshotToolCalls && (updateKind == "tool_call" || status == "completed" || status == "failed") {
		mode = "snapshot"
	}
	facts := map[string]any{"hostTurn": turn, "updateKind": updateKind, "toolMode": mode, "headerBytes": headerBytes}
	if len(id) <= foundation.MetadataBytes {
		facts["toolId"] = id
	}
	if len(visibleTitle) <= 1024 {
		facts["toolTitle"] = visibleTitle
	}
	if len(status) <= 128 {
		facts["toolStatus"] = status
	}
	header, _ := json.Marshal(facts)
	if len(header) > foundation.MetadataBytes {
		delete(facts, "toolId")
		delete(facts, "toolTitle")
		header, _ = json.Marshal(facts)
	}
	key, _, err := f.startMessage(s, foundation.MessageInput{ChatID: s.ID(), SessionID: s.ProviderSessionID(), EventID: foundation.NewID(), Role: "tool", Kind: "provider-update", Metadata: header})
	if err != nil {
		return err
	}
	if err = f.Store.AppendToMessage(context.Background(), key, "text", io.MultiReader(text...)); err != nil {
		return err
	}
	for kind, raw := range map[string]json.RawMessage{"tool_input": input, "tool_output": output, "structured_metadata": meta} {
		if len(raw) > 0 {
			if err = f.Store.AppendToMessage(context.Background(), key, kind, bytes.NewReader(raw)); err != nil {
				return err
			}
		}
	}
	if id != "" {
		if err = f.Store.AppendToMessage(context.Background(), key, "tool_id", strings.NewReader(id)); err != nil {
			return err
		}
	}
	if unknownCount > 0 {
		if err = f.Store.AppendToMessage(context.Background(), key, "tool_content", io.MultiReader(unknown...)); err != nil {
			return err
		}
	}
	for _, picture := range pictures {
		if _, err = f.Store.AddPicture(context.Background(), key, picture.MimeType, base64.NewDecoder(base64.StdEncoding, strings.NewReader(picture.Data))); err != nil {
			return err
		}
	}
	return f.Store.CompleteMessage(context.Background(), key)
}

func (c *TranscriptCapture) freshError(s *Conversation, err error) {
	if err != nil && s != nil {
		c.host.Log("chat", "error", "chat %s capture refused: %v", s.ID(), err)
		EmitChat(c.host.Emit, s, EventTurn, map[string]any{"sessionId": s.ID(), "stopReason": "error", "error": err.Error()})
	}
}

// turnStatus records and returns the exact terminal row while holding the
// same capture lock as all provider updates.
func (f *FoundationCapture) turnStatus(s *Conversation, text string) (foundation.MessageKey, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.identifiedMessageLocked(s, "status", text, false, acp.MessageIdentity{})
}
