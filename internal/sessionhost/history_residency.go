package sessionhost

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// IdleHistoryAfter is the minimum time without history access before eviction.
const IdleHistoryAfter = 5 * time.Minute

// historyResidency has the same lifetime as its conversation. gate serializes
// file loading, replacement and eviction. The remaining fields require mu,
// which is the host's transcript mutex. No caller may acquire gate under mu.
type historyResidency struct {
	gate       sync.Mutex
	mu         *sync.Mutex
	dir        string
	users      int
	unloaded   bool
	lastAccess time.Time
	read       func(string, string) (*Transcript, error)
}

// AcquireHistory pins resident capture state. It must precede the transcript
// mutex. Reloading does not initialize a session or change its stream fence.
// Unbound conversations, including recovery objects, cannot be evicted.
func (c *Conversation) AcquireHistory() (func(), error) {
	r := &c.residency
	r.gate.Lock()
	defer r.gate.Unlock()
	if r.mu == nil {
		return func() {}, nil
	}
	r.mu.Lock()
	if r.unloaded {
		r.mu.Unlock()
		read := r.read
		if read == nil {
			read = ReadTranscript
		}
		tr, err := read(r.dir, c.ID())
		r.mu.Lock()
		if err == nil && (tr.Deleted || tr.SessionID != c.ID()) {
			err = errors.New("the saved chat history no longer belongs to this conversation")
		}
		if err != nil {
			c.history.err = fmt.Errorf("reload chat history: %w", err)
			loadErr := c.history.err
			r.mu.Unlock()
			return nil, loadErr
		}
		c.history.saved, c.history.replay = tr, nil
		c.history.tools, c.history.messages = nil, nil
		c.history.err = nil
		r.unloaded = false
	}
	r.users++
	r.lastAccess = time.Now()
	r.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			r.users--
			r.lastAccess = time.Now()
			r.mu.Unlock()
		})
	}, nil
}

// ReadHistory returns an independent row container. Its immutable strings may
// remain live until the caller releases this returned copy.
func (c *Conversation) ReadHistory(mu *sync.Mutex) (*Transcript, error) {
	release, err := c.AcquireHistory()
	if err != nil {
		return nil, err
	}
	defer release()
	mu.Lock()
	defer mu.Unlock()
	return c.history.SavedLocked(), c.history.err
}

func (c *TranscriptCapture) pinHistory(s *Conversation) (func(), error) {
	if s == nil {
		return func() {}, nil
	}
	release, err := s.AcquireHistory()
	if err != nil && c.host.Log != nil {
		c.host.Log("chat", "error", "chat %s history could not be reloaded: %v", s.ID(), err)
	}
	return release, err
}

// ReleaseIdleHistory never waits for an active reload or reader. It preserves
// stream fences and refuses state that cannot be reconstructed from disk.
func (c *Conversation) ReleaseIdleHistory(now time.Time) bool {
	return c.ReleaseIdleHistoryReport(now) == "released"
}

// ReleaseIdleHistoryReport returns an observable reason for every refusal.
func (c *Conversation) ReleaseIdleHistoryReport(now time.Time) string {
	r := &c.residency
	if !r.gate.TryLock() {
		return "reload_or_replacement"
	}
	defer r.gate.Unlock()
	if r.mu == nil {
		return "unmanaged"
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.unloaded {
		return "already_released"
	}
	if r.users != 0 {
		return "leased"
	}
	if r.lastAccess.IsZero() || now.Sub(r.lastAccess) < IdleHistoryAfter {
		return "recent_access"
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	a, d, t := c.activity, c.details, c.turns
	if a.WorkingLocked() {
		return "turn_or_configuration"
	}
	if a.switching || a.ending != nil {
		return "switch_or_shutdown"
	}
	if len(a.queued) != 0 || a.steer != nil || len(a.carrying) != 0 || t.CapturingLocked() || t.ReservedLocked() || t.PendingCountLocked() != 0 {
		return "pending_prompt_or_steer"
	}
	if d.RestoringLocked() || d.ReplayingLocked() || d.replayHolding || len(d.replayHeld) != 0 || len(d.replayed) != 0 {
		return "replay_or_restore"
	}
	if d.BackgroundCountLocked() != 0 || d.RunningSubagentsLocked() != 0 || d.runtimeInterests != 0 {
		return "background_work"
	}
	h := &c.history
	if h.saved == nil {
		return "no_saved_capture"
	}
	if h.replay != nil {
		return "replay_capture"
	}
	if h.err != nil {
		return "capture_error"
	}
	if h.dirty || !h.saved.Complete {
		return "uncommitted_capture"
	}
	if h.saved.Deleted {
		return "deleted"
	}
	for _, rows := range h.tools {
		if len(rows) != 0 {
			return "open_tool_call"
		}
	}
	if len(h.genericTools) != 0 {
		return "open_tool_call"
	}
	for _, m := range h.saved.Messages {
		if m.Role == "tool" && !validToolLayout(m) {
			return "legacy_or_unsupported_tool_layout"
		}
	}
	h.saved, h.replay = nil, nil
	h.tools, h.messages = nil, nil
	r.unloaded = true
	return "released"
}

// IdleHistoryDue avoids pending-work queries for active or already released
// chats. ReleaseIdleHistoryReport rechecks all conditions before eviction.
func (c *Conversation) IdleHistoryDue(now time.Time) bool {
	r := &c.residency
	if !r.gate.TryLock() {
		return false
	}
	defer r.gate.Unlock()
	if r.mu == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.unloaded && r.users == 0 && c.history.saved != nil && !r.lastAccess.IsZero() && now.Sub(r.lastAccess) >= IdleHistoryAfter
}
