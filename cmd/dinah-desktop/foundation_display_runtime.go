package main

import (
	"context"
	"database/sql"
	"errors"
	"sync"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

const displayRefreshSourceLimit = 64

type displayRefreshTask struct {
	after          string
	started, dirty bool
}
type displayRefreshQueue struct {
	ctx         context.Context
	mu          sync.Mutex
	tasks       map[string]*displayRefreshTask
	ready       []string
	wake, space chan struct{}
	owners      func(context.Context, string, string, int) (foundation.HistoryOwnerPage, error)
	mounted     func(string) bool
	refresh     func(string)
}

func signalDisplay(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (q *displayRefreshQueue) enqueue(source string) {
	for q.ctx.Err() == nil {
		q.mu.Lock()
		if task := q.tasks[source]; task != nil {
			if task.started {
				task.dirty = true
			}
			q.mu.Unlock()
			return
		}
		if len(q.tasks) < displayRefreshSourceLimit {
			q.tasks[source] = &displayRefreshTask{}
			q.ready = append(q.ready, source)
			q.mu.Unlock()
			signalDisplay(q.wake)
			return
		}
		q.mu.Unlock()
		select {
		case <-q.ctx.Done():
			return
		case <-q.space:
		}
	}
}

func (q *displayRefreshQueue) run() {
	for q.ctx.Err() == nil {
		q.mu.Lock()
		if len(q.ready) == 0 {
			q.mu.Unlock()
			select {
			case <-q.ctx.Done():
				return
			case <-q.wake:
			}
			continue
		}
		source := q.ready[0]
		q.ready = q.ready[1:]
		task := q.tasks[source]
		task.started = true
		after := task.after
		q.mu.Unlock()
		page, err := q.owners(q.ctx, source, after, 100)
		if err == nil {
			for _, owner := range page.Owners {
				if q.ctx.Err() != nil {
					return
				}
				if q.mounted(owner) {
					q.refresh(owner)
				}
			}
		}
		q.mu.Lock()
		if err == nil && page.HasMore && page.After != after {
			task.after = page.After
			q.ready = append(q.ready, source)
		} else if err == nil && task.dirty {
			task.after = ""
			task.dirty = false
			q.ready = append(q.ready, source)
		} else {
			delete(q.tasks, source)
			signalDisplay(q.space)
		}
		q.mu.Unlock()
	}
}

func startDisplayRefreshQueue(parent context.Context, owners func(context.Context, string, string, int) (foundation.HistoryOwnerPage, error), mounted func(string) bool, refresh func(string)) (func(string), func()) {
	ctx, cancel := context.WithCancel(parent)
	q := &displayRefreshQueue{ctx: ctx, tasks: map[string]*displayRefreshTask{}, wake: make(chan struct{}, 1), space: make(chan struct{}, 1), owners: owners, mounted: mounted, refresh: refresh}
	done := make(chan struct{})
	go func() { defer close(done); q.run() }()
	return q.enqueue, func() { cancel(); <-done }
}

func (a *App) startFoundationDisplay(parent context.Context) (func(), error) {
	ctx, cancel := context.WithCancel(parent)
	owners := func(ctx context.Context, source, after string, limit int) (foundation.HistoryOwnerPage, error) {
		page, err := a.foundation.VisibleHistoryOwners(ctx, source, after, limit)
		if err != nil && ctx.Err() == nil && !errors.Is(err, sql.ErrNoRows) {
			logf("core", "warning", "display owner refresh failed for %s: %v", source, err)
		}
		return page, err
	}
	enqueue, join := startDisplayRefreshQueue(ctx, owners, func(id string) bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.runtime.HasWindowLocked(id)
	}, a.emitFoundationDisplayRefresh)
	stop, err := a.foundation.StartDisplayProjection(ctx, enqueue)
	if err != nil {
		cancel()
		join()
		return nil, err
	}
	return func() { cancel(); stop(); join() }, nil
}

func (a *App) emitFoundationDisplayRefresh(id string) {
	a.mu.Lock()
	if !a.runtime.HasWindowLocked(id) {
		a.mu.Unlock()
		return
	}
	event := sessionhost.AppendChat(a.runtime.ConversationLocked(id), sessionhost.EventUpdate, map[string]any{"sessionId": id, "update": map[string]string{"sessionUpdate": "foundation_changed"}})
	a.mu.Unlock()
	event.Emit(a.emit)
}
