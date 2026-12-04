package sessionhost

import (
	"encoding/json"
	"fmt"

	"studio/internal/acp"
)

// IdleConfigOptions is an explicit adapter guarantee. Connections implement it
// when their owned configuration adapter cannot change an option mid-turn.
// A connection without this contract retains ordinary ACP configuration.
type IdleConfigOptions interface {
	ConfigOptionRequiresIdle(acp.ConfigOption) bool
}

type pendingOption struct {
	value      json.RawMessage
	attachment *NativeAttachment
	connection Connection
}

func (c *Conversation) pendingOptionsLocked() map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(c.pendingOptions))
	for id, p := range c.pendingOptions {
		out[id] = append(json.RawMessage(nil), p.value...)
	}
	return out
}

// PendingOptions reports selected next-turn values without changing active state.
func (c *Conversation) PendingOptions() map[string]json.RawMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pendingOptionsLocked()
}

// optionBoundary orders pending application and the turn state transition with
// every explicit setter. The caller must be outside the native prompt call.
func (t *TurnIO) optionBoundary(s *Conversation, transition func()) {
	release := s.ReadNativeAttachment()
	defer release()
	s.configuration.Lock()
	defer s.configuration.Unlock()
	if t.host.Options != nil {
		t.host.Options().applyPending(s)
	}
	transition()
}

// applyPending requires the configuration mutex and an attachment read lease.
func (o *Options) applyPending(s *Conversation) {
	s.mu.Lock()
	pending := make(map[string]pendingOption, len(s.pendingOptions))
	for id, p := range s.pendingOptions {
		pending[id] = p
	}
	ready := s.activity.ReadyLocked()
	s.mu.Unlock()
	if len(pending) == 0 {
		return
	}
	if !ready || o.host.Conversation(s.ID()) != s {
		s.mu.Lock()
		s.pendingOptions = nil
		s.mu.Unlock()
		EmitOptions(o.host.Emit, s, nil)
		return
	}
	conn := o.host.Connection(s)
	// Snapshot order, then validate each choice against the current catalog.
	// A model write can change which effort values are offered.
	order := s.Options()
	apply := func(id string, p pendingOption) {
		s.mu.Lock()
		_, stillPending := s.pendingOptions[id]
		delete(s.pendingOptions, id)
		s.mu.Unlock()
		if !stillPending {
			return
		}
		if p.attachment != s.attachment.Load() || p.connection != conn {
			return
		}
		_, change, err := o.setRecorded(s, id, p.value, "", nil, false, false)
		if err == nil && !change.Applied {
			err = ErrOptionUnconfirmed
		}
		if err != nil {
			EmitOptionFailure(o.host.Emit, s, fmt.Errorf("Could not apply the next-turn setting %s: %w", id, err))
		}
	}
	for _, option := range order {
		if p, ok := pending[option.ID]; ok {
			delete(pending, option.ID)
			apply(option.ID, p)
		}
	}
	for id, p := range pending {
		apply(id, p)
	}
	EmitOptions(o.host.Emit, s, nil)
}
