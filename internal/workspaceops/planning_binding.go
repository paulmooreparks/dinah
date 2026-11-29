package workspaceops

import (
	"context"
	"sync"
)

// PlanningBinding belongs to trusted composition. Only Port is given to adapters.
type PlanningBinding struct {
	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	plan   func(context.Context, PlanRequest, []byte) (Review, error)
	closed bool
	active int
	joined chan struct{}
}

type planningPort struct{ binding *PlanningBinding }

func NewPlanningBinding(parent context.Context, plan func(context.Context, PlanRequest, []byte) (Review, error)) *PlanningBinding {
	ctx, cancel := context.WithCancel(parent)
	return &PlanningBinding{ctx: ctx, cancel: cancel, plan: plan, joined: make(chan struct{})}
}

func (b *PlanningBinding) Port() PlanningPort { return planningPort{binding: b} }

func (p planningPort) PlanWorkspaceOperation(caller context.Context, req PlanRequest, data []byte) (Review, error) {
	b := p.binding
	b.mu.Lock()
	if b.closed || b.ctx.Err() != nil || b.plan == nil {
		b.mu.Unlock()
		return Review{}, ErrNotAuthorized
	}
	if err := caller.Err(); err != nil {
		b.mu.Unlock()
		return Review{}, err
	}
	b.active++
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.active--
		if b.closed && b.active == 0 {
			close(b.joined)
		}
		b.mu.Unlock()
	}()
	// Caller values cannot carry a host's person-only confirmation authority.
	ctx, cancel := context.WithCancel(b.ctx)
	stop := context.AfterFunc(caller, cancel)
	defer func() { stop(); cancel() }()
	return b.plan(ctx, req, data)
}

func (b *PlanningBinding) CloseAdmission() {
	b.mu.Lock()
	if !b.closed {
		b.closed = true
		b.cancel()
		if b.active == 0 {
			close(b.joined)
		}
	}
	b.mu.Unlock()
}

func (b *PlanningBinding) Shutdown(ctx context.Context) error {
	b.CloseAdmission()
	select {
	case <-b.joined:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
