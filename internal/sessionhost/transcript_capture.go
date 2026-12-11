package sessionhost

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"studio/internal/acp"
	"studio/internal/foundation"
	"studio/internal/providers"
)

//go:embed transcript_capture.go
var TranscriptCaptureSource []byte

// TranscriptCapture shares the shell transcript mutex with continuation work.
// Its callbacks under that mutex must not acquire it again. Conversation history
// operations acquire the conversation mutex after this shared mutex.
type TranscriptCapture struct {
	mu   *sync.Mutex
	host TranscriptCaptureHost
}

type TranscriptCaptureHost struct {
	Foundation *FoundationCapture

	// Session and FlushReplay run outside the shared transcript mutex.
	Session        func(string) *Conversation
	FlushReplay    func(*Conversation)
	ReplayBatch    int
	StateDir       func() string
	VisibleText    func(string) string
	NewVisibleText func() *VisibleTextStream
	RedactText     func(string) string
	Log            func(string, string, string, ...any)
	TurnEnd        func(string, string, error)
	Emit           func(string, any)
}

func NewTranscriptCapture(mu *sync.Mutex, host TranscriptCaptureHost) *TranscriptCapture {
	return &TranscriptCapture{mu: mu, host: host}
}

func (c *TranscriptCapture) Initialize(s *Conversation, replay bool) {
	if c.host.Foundation != nil {
		chat, err := c.host.Foundation.Store.Chat(context.Background(), s.ID())
		if err != nil {
			c.freshError(s, err)
			return
		}
		var pending *importedReplayCapture
		if replay {
			target, err := c.host.Foundation.Store.BeginImportedReplay(context.Background(), s.ID(), s.ProviderSessionID(), s.NativeID(), s.Provider(), chat.Generation)
			if err != nil {
				c.freshError(s, err)
			} else if target != nil {
				pending = &importedReplayCapture{target: target}
			}
		}
		s.mu.Lock()
		s.importedReplay = pending
		s.foundationCapture = c.host.Foundation
		s.foundationGeneration = chat.Generation
		s.mu.Unlock()
		s.residency.unloaded = false
		return
	}
	s.residency.gate.Lock()
	defer s.residency.gate.Unlock()
	c.mu.Lock()
	s.residency.mu, s.residency.dir = c.mu, c.host.StateDir()
	s.residency.lastAccess.Store(time.Since(idleHistoryClock).Nanoseconds())
	defer c.mu.Unlock()
	s.InitializeHistoryLocked(c.host.StateDir(), replay)
	s.residency.unloaded = false
	s.residency.state.CompareAndSwap(-1, 0)
	s.residency.lastAccess.Store(time.Since(idleHistoryClock).Nanoseconds())
}

// Resume opens the chat's saved copy for a reopen without a replay and returns
// why the copy could not be used, or "" when it was (history.go).
func (c *TranscriptCapture) Resume(s *Conversation) string {
	if c.host.Foundation != nil {
		c.Initialize(s, false)
		return ""
	}
	s.residency.gate.Lock()
	defer s.residency.gate.Unlock()
	c.mu.Lock()
	s.residency.mu, s.residency.dir = c.mu, c.host.StateDir()
	s.residency.lastAccess.Store(time.Since(idleHistoryClock).Nanoseconds())
	defer c.mu.Unlock()
	reason := s.ResumeHistoryLocked(c.host.StateDir())
	if reason == "" {
		s.residency.unloaded = false
		s.residency.state.CompareAndSwap(-1, 0)
	}
	return reason
}

func (c *TranscriptCapture) FinishReplay(s *Conversation, succeeded bool) {
	if c.host.Foundation != nil {
		c.finishImportedReplay(s, succeeded)
		return
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return
	}
	defer release()
	c.mu.Lock()
	defer c.mu.Unlock()
	replace := false
	if succeeded {
		m, shouldReplace := s.HistoryPrepareReplayLocked()
		replace = shouldReplace
		if replace {
			c.host.Log("chat", "warning", "chat %s replayed a %s message its saved copy lacked, so the replay is now its saved copy: %.300q", s.ID(), m.Role, m.Text)
		}
	}
	s.HistoryFinishPreparedReplayLocked(c.host.StateDir(), succeeded, replace)
}

func (c *TranscriptCapture) RecordMessage(s *Conversation, role, text string, unsupported bool, merge bool) {
	if c.host.Foundation != nil {
		if s != nil {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.freshError(s, c.host.Foundation.message(s, role, c.host.VisibleText(text), merge))
		}
		return
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return
	}
	defer release()
	replay := s.Replaying()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recordMessageLocked(s, replay, role, text, unsupported, merge)
}

func (c *TranscriptCapture) recordMessageLocked(s *Conversation, replay bool, role, text string, unsupported bool, merge bool) {
	s.HistoryRecordMessageLocked(replay, s.ID(), role, c.host.VisibleText(text), unsupported, merge)
}

// RecordUpdate records an update of the conversation in the saved history.
func (c *TranscriptCapture) RecordUpdate(s *Conversation, update json.RawMessage) {
	if c.host.Foundation != nil {
		c.freshError(s, c.host.Foundation.update(s, update, c.host.VisibleText))
		return
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return
	}
	defer release()
	if s == nil {
		return
	}
	replay := s.Replaying()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recordUpdateLocked(s, replay, update)
}

// RecordUpdateLogged records a live update in the saved history and, when
// logIt is set, appends it to the chat's event log in the same critical
// section, so that a saved copy written at any moment holds exactly the
// updates the log has numbered up to the head it records. It returns the
// event to emit once the section is left, or nil when nothing was logged.
// Updates of a replay are recorded and numbered by their own path.
func (c *TranscriptCapture) RecordUpdateLogged(s *Conversation, update json.RawMessage, logIt bool) *LoggedEvent {
	var kind struct {
		Type string `json:"sessionUpdate"`
	}
	if json.Unmarshal(update, &kind) == nil && metadataOnlyUpdate(kind.Type) {
		// Metadata belongs to the conversation's small state. It changes no
		// transcript row and must not make a released history resident or be
		// replaced with foundation_changed.
		if logIt && s != nil {
			c.mu.Lock()
			defer c.mu.Unlock()
			return AppendChat(s, EventUpdate, map[string]any{"sessionId": s.ID(), "update": update})
		}
		return nil
	}
	if c.host.Foundation != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		ref := &foundationReplyReference{}
		if err := c.host.Foundation.update(s, update, c.host.VisibleText, ref); err != nil {
			ref.err = err
			c.freshError(s, err)
			if s != nil {
				logged := AppendChat(s, EventUpdate, map[string]any{"sessionId": s.ID(), "update": map[string]string{"sessionUpdate": "foundation_changed"}})
				logged.replyRef = ref
				return logged
			}
			return nil
		}
		if logIt && s != nil {
			logged := AppendChat(s, EventUpdate, map[string]any{"sessionId": s.ID(), "update": map[string]string{"sessionUpdate": "foundation_changed"}})
			logged.replyRef = ref
			return logged
		}
		return nil
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return nil
	}
	defer release()
	if s == nil {
		return nil
	}
	replay := s.Replaying()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recordUpdateLocked(s, replay, update)
	if captureAfterRecord != nil {
		captureAfterRecord()
	}
	if !logIt {
		return nil
	}
	return AppendChat(s, EventUpdate, map[string]any{"sessionId": s.ID(), "update": update})
}

// captureAfterRecord is a test hook, called between recording a live update
// and appending it, which is where another writer of the saved copy would
// have to get in for the two to disagree.
var captureAfterRecord func()

func (c *TranscriptCapture) recordUpdateLocked(s *Conversation, replay bool, update json.RawMessage) {
	var u struct {
		acp.MessageIdentity
		Type       string          `json:"sessionUpdate"`
		ToolCallID string          `json:"toolCallId"`
		Title      string          `json:"title"`
		Status     string          `json:"status"`
		Content    json.RawMessage `json:"content"`
	}
	if json.Unmarshal(update, &u) != nil {
		return
	}
	switch u.Type {
	case "dinah_status":
		// A line Dinah's own code says in the chat, such as turns set aside to
		// make room in a full window. A replay does not have it, so it is kept
		// only as it happens.
		var line struct {
			Text string `json:"text"`
			Kind string `json:"kind"`
		}
		if json.Unmarshal(update, &line) == nil && line.Text != "" && !replay {
			s.HistoryRecordStatusLocked(replay, s.ID(), c.host.VisibleText(line.Text), line.Kind)
		}
	case "user_message_chunk", "agent_message_chunk":
		if u.Type == "user_message_chunk" && !replay {
			return
		}
		var content acp.ContentBlock
		if json.Unmarshal(u.Content, &content) != nil {
			return
		}
		if u.Type == "agent_message_chunk" && content.Type == "text" && u.Identified() {
			s.HistoryRecordIdentifiedMessageLocked(replay, u.MessageIdentity, content.Text, c.host.VisibleText)
			return
		}
		role := "agent"
		if u.Type == "user_message_chunk" {
			role = "you"
		}
		if role == "you" && content.Type == "image" {
			c.recordMessageLocked(s, replay, role, "", true, false)
			c.recordImageLocked(s, replay, content)
		} else {
			c.recordMessageLocked(s, replay, role, content.Text, content.Type != "text", u.Type == "agent_message_chunk")
		}
	case "tool_call", "tool_call_update":
		beforeLate := s.history.lateToolUpdates
		defer func() {
			if s.history.lateToolUpdates != beforeLate && c.host.Log != nil {
				c.host.Log("chat", "info", "late tool update provider=%s kind=%s count=%d", s.Provider(), u.Type, s.history.lateToolUpdates)
			}
		}()
		var parts []struct {
			Type    string           `json:"type"`
			Content acp.ContentBlock `json:"content"`
			Path    string           `json:"path"`
			OldText *string          `json:"oldText"`
			NewText string           `json:"newText"`
		}
		_ = json.Unmarshal(u.Content, &parts)
		var content []string
		unsupported := false
		for _, part := range parts {
			if part.Type == "diff" {
				old := ""
				if part.OldText != nil {
					old = *part.OldText
				}
				content = append(content, "File: "+part.Path+"\nPrevious text:\n"+old+"\nUpdated text:\n"+part.NewText)
			} else if part.Type == "content" && part.Content.Type == "text" {
				content = append(content, part.Content.Text)
			} else if part.Type == "content" && part.Content.Type == "resource" && part.Content.Resource != nil && part.Content.Resource.Blob == "" {
				content = append(content, part.Content.Resource.URI+"\n"+part.Content.Resource.Text)
			} else {
				unsupported = true
			}
		}
		if u.ToolCallID != "" && providers.For(s.Provider()).SnapshotToolCalls {
			s.HistoryRecordSnapshotToolLocked(replay, s.ID(), u.ToolCallID, u.Type == "tool_call" || terminalToolStatus(u.Status), c.host.VisibleText(u.Title), u.Status, content, unsupported, c.host.VisibleText, c.host.NewVisibleText)
			return
		}
		// The Claude adapter streams a call as updates that its history
		// replay has merged, so its calls are recorded as the replay has
		// them (history.go, RecordToolLocked). Measured on 29 October 2026
		// with the adapter's own protocol traffic; the other providers are
		// recorded one row for each event as before.
		if u.ToolCallID != "" && providers.For(s.Provider()).MergedToolCalls {
			s.HistoryRecordToolLocked(replay, s.ID(), u.ToolCallID, u.Type == "tool_call", u.Title, u.Status, content, unsupported)
			return
		}
		var lines []string
		if u.Title != "" {
			lines = append(lines, u.Title)
		}
		if u.Status != "" {
			lines = append(lines, "Status: "+u.Status)
		}
		c.recordMessageLocked(s, replay, "tool", strings.Join(append(lines, content...), "\n"), unsupported, false)
		if !replay {
			s.history.observeGenericTool(u.ToolCallID, u.Type == "tool_call", u.Status)
		}
	}
}

func (c *TranscriptCapture) ConsumeHandoff(s *Conversation) {
	if c.host.Foundation != nil {
		return
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return
	}
	defer release()
	c.mu.Lock()
	defer c.mu.Unlock()
	s.HistoryConsumeHandoffLocked(c.host.StateDir())
}

func (c *TranscriptCapture) RecordPrompt(s *Conversation, p *Prompt) *TurnMessageRef {
	if c.host.Foundation != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		key, err := c.host.Foundation.prompt(s, p, c.host.VisibleText)
		c.freshError(s, err)
		var ref *TurnMessageRef
		if err == nil && key.Seq != 0 {
			ref = turnMessageRef(s, key)
		}
		AppendChat(s, EventUpdate, map[string]any{"sessionId": s.ID(), "update": map[string]string{"sessionUpdate": "foundation_changed"}}).Emit(c.host.Emit)
		return ref
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return nil
	}
	defer release()
	unsupported := false
	var text []string
	for _, b := range p.Blocks() {
		if b.Type == "text" {
			text = append(text, b.Text)
		} else if b.Type == "resource" && b.Resource != nil && b.Resource.Blob == "" {
			text = append(text, b.Resource.URI+"\n"+b.Resource.Text)
		} else {
			unsupported = true
		}
	}
	if len(text) == 0 {
		text = append(text, p.Text())
	}
	if len(p.Delivered()) > 0 {
		// Messages the bus delivered are their senders' words, not the
		// person's, and are kept as entries of their own (delivered.go).
		c.RecordDelivered(s, strings.Join(text, "\n\n"), p.Delivered())
	} else {
		c.RecordMessage(s, "you", strings.Join(text, "\n\n"), unsupported, false)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s.HistoryFinishPromptLocked(c.host.StateDir(), p.Blocks(), p.qid)
	return nil
}

// FinishTurn ends a turn in the saved history: it records how the turn ended
// and writes the saved copy.
func (c *TranscriptCapture) FinishTurn(s *Conversation, err error, reason string) {
	if c.host.Foundation != nil {
		c.RecordTurnEnd(s, err, reason)
		c.freshError(s, c.host.Foundation.finish(s))
		return
	}
	release, loadErr := c.pinHistory(s)
	if loadErr != nil {
		return
	}
	defer release()
	c.RecordTurnEnd(s, err, reason)
	c.mu.Lock()
	defer c.mu.Unlock()
	s.HistoryFinishTurnLocked(c.host.StateDir())
}

// RecordTurnEnd records how a turn ended without writing the saved copy yet.
// The turn loop writes it with CommitTurn, once the turn's event is known.
func (c *TranscriptCapture) RecordTurnEnd(s *Conversation, err error, reason string) *TurnMessageRef {
	status := "Turn ended: " + reason
	if err != nil {
		status = "Turn failed; its effects may need verification before retry: " + err.Error()
	}
	var ref *TurnMessageRef
	if c.host.Foundation != nil && s != nil {
		c.mu.Lock()
		key, captureErr := c.host.Foundation.turnStatus(s, c.host.VisibleText(status))
		c.freshError(s, captureErr)
		if captureErr != nil {
			// Give the owner its exact turn identity for cleanup, without
			// claiming a persisted terminal key that could fence a copy.
			key = foundation.MessageKey{ChatID: s.ID()}
		}
		ref = turnMessageRef(s, key)
		c.mu.Unlock()
	} else {
		c.RecordMessage(s, "status", status, false, false)
	}
	c.host.TurnEnd(s.ID(), reason, err)
	return ref
}

// CommitTurn appends the turn's agent:turn event to the chat's log and writes
// the saved copy in one critical section, so that the copy, which holds how
// the turn ended, and the log number it records, which includes the event that
// says so, agree. It returns the event to emit once the section is left.
func (c *TranscriptCapture) CommitTurn(s *Conversation, turn map[string]any) *LoggedEvent {
	if c.host.Foundation != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.freshError(s, c.host.Foundation.finish(s))
		// The turn runner still owns its submission gate. Snapshot the same
		// identity used by capture before another StartTurn can advance it.
		_, hostTurn, _ := s.foundationReplyState()
		terminal := make(map[string]any, len(turn)+2)
		for key, value := range turn {
			terminal[key] = value
		}
		terminal["hostTurn"] = strconv.FormatUint(hostTurn, 10)
		terminal["providerSessionId"] = s.ProviderSessionID()
		return AppendChat(s, EventTurn, terminal)
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return nil
	}
	defer release()
	c.mu.Lock()
	defer c.mu.Unlock()
	logged := AppendChat(s, EventTurn, turn)
	s.HistoryFinishTurnLocked(c.host.StateDir())
	return logged
}

func (c *TranscriptCapture) RecordImage(s *Conversation, image acp.ContentBlock) {
	if c.host.Foundation != nil {
		c.freshError(s, c.host.Foundation.picture(s, image))
		return
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return
	}
	defer release()
	if image.Data == "" {
		return
	}
	replay := s.Replaying()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recordImageLocked(s, replay, image)
}

func (c *TranscriptCapture) recordImageLocked(s *Conversation, replay bool, image acp.ContentBlock) {
	if image.Data == "" {
		return
	}
	s.HistoryRecordImageLocked(replay, s.ID(), image)
}

func (c *TranscriptCapture) RecordDelivered(s *Conversation, promptText string, entries []ConversationMessage) {
	if c.host.Foundation != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		for _, m := range entries {
			m.Text = c.host.RedactText(m.Text)
			c.freshError(s, c.host.Foundation.record(s, m))
		}
		return
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return
	}
	defer release()
	c.mu.Lock()
	defer c.mu.Unlock()
	cleanPrompt := c.host.VisibleText(promptText)
	cleaned := make([]ConversationMessage, len(entries))
	for i, e := range entries {
		cleaned[i] = e
		cleaned[i].Text = c.host.RedactText(e.Text)
	}
	s.HistoryRecordDeliveredLocked(s.ID(), cleanPrompt, cleaned)
}

// RecordSent records a message the chat sent in a team's group chat and says so to the page, once for each message; the entry
// keeps the group and the message's number, so a window folds a run of team traffic without reading tool calls or prose.
func (c *TranscriptCapture) RecordSent(s *Conversation, d DeliveredMessage, text string) bool {
	if c.host.Foundation != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		err := c.host.Foundation.record(s, ConversationMessage{Role: "sent", Text: c.host.RedactText(text), Delivered: &d})
		c.freshError(s, err)
		return err == nil
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return false
	}
	defer release()
	c.mu.Lock()
	clean := c.host.RedactText(text)
	added := s.HistoryRecordSentLocked(c.host.StateDir(), s.ID(), d, clean)
	c.mu.Unlock()
	if added {
		// The event carries the redacted text, as the saved entry does, so an export made before a reload keeps it.
		EmitChat(c.host.Emit, s, EventTeamSent, map[string]any{"sessionId": s.ID(), "message": d, "text": clean})
	}
	return added
}

func (c *TranscriptCapture) ReplayBoundary(s *Conversation, kind string) {
	if c.host.Foundation != nil {
		return
	}
	// Metadata can settle a held replayed user message. Outside replay it
	// has no boundary to change and must not load a released history.
	if s == nil || !s.Replaying() {
		return
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return
	}
	defer release()
	state := s.State()
	replaying, holding := state.Replaying, state.HoldingReplay

	if !replaying {
		return
	}
	if kind != "user_message_chunk" {
		if holding {
			c.SettleReplay(s)
		}
		return
	}
	if holding {
		return
	}
	c.mu.Lock()
	start := s.HistoryReplayLengthLocked()
	c.mu.Unlock()
	s.BeginHeldReplay(start)
}

func (c *TranscriptCapture) SettleReplay(s *Conversation) {
	if c.host.Foundation != nil {
		return
	}
	release, err := c.pinHistory(s)
	if err != nil {
		return
	}
	defer release()
	held, start := s.DrainHeldReplay()
	if len(held) == 0 {
		return
	}
	out := held
	c.mu.Lock()
	out = s.HistoryRestoreDeliveryLocked(s.ID(), held, start)
	c.mu.Unlock()
	full := s.QueueReplay(out, c.host.ReplayBatch)
	if full {
		c.host.FlushReplay(s)
	}
}

func (c *TranscriptCapture) Tombstone(id string) error {
	if c.host.Foundation != nil {
		return errors.New("fresh chat deletion is not yet connected")
	}
	s := c.host.Session(id)
	if s != nil {
		s.residency.gate.Lock()
		defer s.residency.gate.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tr, err := ReadTranscript(c.host.StateDir(), id)
	if err != nil {
		return nil
	}
	tr.Deleted = true
	tr.Messages, tr.ParentHistory = nil, nil
	tr.Handoff, tr.Summary, tr.CaptureError = "", "", ""
	tr.PendingHandoff, tr.Unsupported = false, false
	if s != nil {
		s.HistoryReplaceDeletedLocked(tr)
	}
	return WriteTranscript(c.host.StateDir(), tr)
}

// metadataOnlyUpdate lists only protocol updates that do not change saved rows.
// Unknown kinds keep the capture path so a new transcript-bearing update cannot
// be silently treated as metadata.
func metadataOnlyUpdate(kind string) bool {
	switch kind {
	case "config_option_update", "available_commands_update", "session_info_update", "usage_update":
		return true
	}
	return false
}

// TurnMessageRef is the persisted row and the owner identity of its turn.
type TurnMessageRef struct {
	Key        foundation.MessageKey
	Session    string
	Generation int64
	Turn       uint64
}

func turnMessageRef(s *Conversation, key foundation.MessageKey) *TurnMessageRef {
	_, turn, generation := s.foundationReplyState()
	return &TurnMessageRef{Key: key, Session: s.ProviderSessionID(), Generation: generation, Turn: turn}
}
