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
	tools      []historyToolDescriptor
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
		tr, err := ReadTranscript(r.dir, c.ID())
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
		toolRows, err := restoreHistoryTools(tr, r.tools)
		if err != nil {
			c.history.err = err
			r.mu.Unlock()
			return nil, err
		}
		c.history.saved, c.history.replay = tr, nil
		c.history.tools, c.history.messages = toolRows, nil
		c.history.err = nil
		r.tools = nil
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
	if r.unloaded || r.users != 0 || r.lastAccess.IsZero() || now.Sub(r.lastAccess) < IdleHistoryAfter {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	a, d, t := c.activity, c.details, c.turns
	if a.WorkingLocked() || a.switching || a.ending != nil || len(a.queued) != 0 || a.steer != nil || len(a.carrying) != 0 ||
		d.RestoringLocked() || d.ReplayingLocked() || d.replayHolding || len(d.replayHeld) != 0 || len(d.replayed) != 0 ||
		d.BackgroundCountLocked() != 0 || d.RunningSubagentsLocked() != 0 || d.runtimeInterests != 0 || t.CapturingLocked() || t.ReservedLocked() || t.PendingCountLocked() != 0 {
		return false
	}
	h := &c.history
	if h.saved == nil || h.replay != nil || h.err != nil || h.dirty || !h.saved.Complete || h.saved.Deleted {
		return false
	}
	descriptors, ok := describeHistoryTools(h)
	if !ok {
		return false
	}
	r.tools = descriptors
	h.saved, h.replay = nil, nil
	h.tools, h.messages = nil, nil
	r.unloaded = true
	return true
}
