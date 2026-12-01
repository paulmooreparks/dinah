package main

import (
	"context"
	"runtime/debug"
	"sync"
	"time"
)

// releaseIdleChatHistories uses the existing host-owned cleanup timer. It does
// not close providers, page windows or event logs. Registry callbacks and
// pending-work queries run before acquiring a conversation's history owner.
func (a *App) releaseIdleChatHistories(now time.Time) {
	a.releaseChatHistories(now, false)
}

func (a *App) releaseChatHistories(now time.Time, startup bool) {
	a.mu.Lock()
	chats := a.runtime.ConversationsLocked()
	a.mu.Unlock()
	released := 0
	held := make(map[string]int)
	for _, chat := range chats {
		if !startup && !chat.IdleHistoryDue(now) {
			continue
		}
		if a.permissions().HasPending(chat.ID()) {
			held["permission"]++
			continue
		}
		invocations, err := conversationAppletInvocations(chat.Cwd(), chat.ID())
		if err != nil {
			held["invocation_query_failed"]++
			continue
		}
		pending := false
		for _, invocation := range invocations {
			if invocation.Status == "running" || invocation.Status == "waiting" {
				pending = true
				break
			}
		}
		if !pending {
			reason := ""
			if startup {
				reason = chat.ReleaseStartupHistoryReport()
			} else {
				reason = chat.ReleaseIdleHistoryReport(now)
			}
			if reason == "released" {
				released++
			} else {
				held[reason]++
			}
		} else {
			held["invocation"]++
		}
	}
	// This sweep runs on the cleanup worker, outside the registry, history and
	// conversation locks. Request an OS return once after a successful batch.
	if released > 0 || startup {
		began := time.Now()
		debug.FreeOSMemory()
		logf("chat", "info", "history sweep startup=%t released=%d held=%v; memory return took %s", startup, released, held, time.Since(began))
	}
}

// startupHistorySettleDelay is separate from the ordinary five-minute idle age.
// App.startup completion is the host bootstrap settle signal. One later pass
// may release recent histories; all pending-work and publication checks remain.
const startupHistorySettleDelay = 30 * time.Second

type startupHistoryRelease struct {
	mu      sync.Mutex
	stopped bool
	cancel  context.CancelFunc
	done    chan struct{}
}

func (a *App) startStartupHistoryRelease(ctx context.Context) {
	a.startupHistory.start(ctx, startupHistorySettleDelay, func() { a.releaseChatHistories(time.Now(), true) })
}

func (s *startupHistoryRelease) start(parent context.Context, delay time.Duration, sweep func()) {
	s.mu.Lock()
	if s.stopped || s.done != nil {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	s.cancel, s.done = cancel, done
	s.mu.Unlock()
	go func() {
		defer close(done)
		defer cancel()
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if ctx.Err() == nil {
				sweep()
			}
		}
	}()
}

func (s *startupHistoryRelease) stop() {
	s.mu.Lock()
	s.stopped = true
	cancel, done := s.cancel, s.done
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}
