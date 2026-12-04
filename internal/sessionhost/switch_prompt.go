package sessionhost

import (
	"context"
	"errors"

	"studio/internal/acp"
)

// RunSwitchPrompt submits one handoff through the existing capture runner while
// ordinary sends remain gated. The caller owns switching and has drained the
// source runner before publishing this attachment generation.
func (t *TurnIO) RunSwitchPrompt(ctx context.Context, s *Conversation, generation int64, p Prompt, call func(context.Context, Connection, acp.PromptParams, any) error) (called bool, callErr error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if call == nil || p.Asked() {
		return false, errors.New("invalid handoff prompt")
	}
	t.mu.Lock()
	if t.closing {
		t.mu.Unlock()
		return false, errors.New("turn admission is closed")
	}
	s.mu.Lock()
	valid := s.foundationCapture != nil && s.foundationGeneration == generation && s.activity.SwitchingLocked() && s.activity.OpenLocked() && !s.activity.WorkingLocked() && s.providerRuns == 0
	if !valid {
		s.mu.Unlock()
		t.mu.Unlock()
		return false, errors.New("the provider attachment changed before the handoff")
	}
	s.activity.StartWorkLocked()
	s.beginProviderRunLocked()
	s.mu.Unlock()
	t.running.Add(1)
	t.mu.Unlock()
	defer t.running.Done()
	defer s.endProviderRun()
	p.ownedCall = func(conn Connection, params acp.PromptParams, out any) error {
		if callErr = ctx.Err(); callErr != nil {
			return callErr
		}
		called = true
		callErr = call(ctx, conn, params, out)
		return callErr
	}
	t.run(s, &p)
	if !called && callErr == nil {
		callErr = errors.New("the handoff was not submitted")
	}
	return called, callErr
}
