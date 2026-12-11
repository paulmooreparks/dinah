package main

import (
	"context"
	"sync"
	"time"

	"studio/internal/sessionhost"
)

const scopedLeadRetryTimeout = 2 * time.Second

var scopedLeadRetryDelays = [...]time.Duration{200 * time.Millisecond, time.Second}

// Retries are only admitted by a confirmed pre-send copy failure. They are
// tracked as host work by TurnIO, and stop with the Foundation host.
type scopedLeadRetryContext struct {
	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	stopped bool
}

func (a *App) scopedLeadRetryContext() context.Context {
	r := &a.leadCopyRetries
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return nil
	}
	if r.ctx == nil {
		r.ctx, r.cancel = context.WithCancel(context.Background())
	}
	return r.ctx
}

func (a *App) stopScopedLeadRetries() {
	r := &a.leadCopyRetries
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = true
	if r.cancel != nil {
		r.cancel()
	}
}

func (a *App) finishScopedLeadCopy(s *Session, end *sessionhost.TurnMessageRef) {
	if a.copyScopedAnswerToLead(s, end) {
		a.scheduleScopedLeadRetry(s, *end)
	}
}

func (a *App) scheduleScopedLeadRetry(s *Session, end sessionhost.TurnMessageRef) {
	key := scopedLeadKey(s, end)
	v, ok := a.scopedLeadCopies.Load(key)
	if !ok {
		return
	}
	pending := v.(*scopedLeadCopy)
	pending.mu.Lock()
	if pending.retryScheduled {
		pending.mu.Unlock()
		return
	}
	pending.retryScheduled = true
	pending.mu.Unlock()
	ctx := a.scopedLeadRetryContext()
	if ctx == nil || !a.turnIO().StartWork(func() {
		// Completion, exhaustion and cancellation all release the in-memory
		// reference. No later prompt or periodic sweep is required.
		defer a.scopedLeadCopies.CompareAndDelete(key, pending)
		for _, delay := range scopedLeadRetryDelays {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			attemptCtx, cancel := context.WithTimeout(ctx, scopedLeadRetryTimeout)
			again := a.attemptScopedLeadCopy(attemptCtx, s, &end)
			cancel()
			if !again {
				return
			}
		}
		logf("bus", "warning", "passive lead copy retry budget exhausted for chat %s", s.ID())
	}) {
		a.scopedLeadCopies.CompareAndDelete(key, pending)
	}
}
