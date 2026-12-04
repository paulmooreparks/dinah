package foundation

import (
	"context"
	"sync"
	"time"
)

// StartHistoryReclamation belongs to the application's storage-service lifetime.
// Its owner must call the returned cancel/join function before closing the store.
// It scans indexed pending identities only, never startup history bodies.
func (s *Store) StartHistoryReclamation(parent context.Context, onReclaimed func(string), onError func(string, error)) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		after := ""
		for ctx.Err() == nil {
			pending, err := s.PendingHistoryReclamation(ctx, after, 32)
			if err != nil && ctx.Err() == nil && onError != nil {
				onError("", err)
			}
			if err == nil && len(pending) > 0 {
				for _, id := range pending {
					if ctx.Err() != nil {
						return
					}
					finished, e := s.ReclaimHistoryBatch(ctx, id)
					if e != nil && ctx.Err() == nil && onError != nil {
						onError(id.ChatID, e)
					}
					if e == nil && finished && onReclaimed != nil {
						onReclaimed(id.ChatID)
					}
					after = id.ChatID
				}
				continue
			}
			after = ""
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(cancel); <-done }
}
