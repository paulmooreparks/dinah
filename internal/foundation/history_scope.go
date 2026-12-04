package foundation

import (
	"context"
	"io"
	"sync/atomic"
)

type historyScopeKey struct{}
type historyScope struct {
	store   *Store
	chat    string
	active  atomic.Bool
	segment string
	fence   int64
	bounded bool
}

func (s *Store) segmentHistoryContext(ctx context.Context, chat, segment string, fence int64) (context.Context, func()) {
	scope := &historyScope{store: s, chat: chat, segment: segment, fence: fence, bounded: true}
	scope.active.Store(true)
	return context.WithValue(ctx, historyScopeKey{}, scope), func() { scope.active.Store(false) }
}

func wholeHistoryScopeAllowed(ctx context.Context) error {
	if scope, ok := ctx.Value(historyScopeKey{}).(*historyScope); ok && scope.bounded {
		return ErrHandoffDenied
	}
	return nil
}

// These synchronous preparation helpers are called only while the core owns
// the source serializer. Their scope never enters allocation or async dispatch.
func (s *Store) createSerializedSwitchExport(ctx context.Context, chat Chat, through int64, write func(context.Context, Chat, int64, io.Writer) error) (switchExport, error) {
	ctx, expire := s.serializedHistoryContext(ctx, chat.ID)
	defer expire()
	return s.createSwitchExport(ctx, chat, through, write)
}

func (s *Store) serializedHandoffBrief(ctx context.Context, chat string, through int64, path string) (string, error) {
	ctx, expire := s.serializedHistoryContext(ctx, chat)
	defer expire()
	return s.HandoffBrief(ctx, chat, through, path)
}

// Caller owns this chat's serializer until the returned expiration is called.
func (s *Store) serializedHistoryContext(ctx context.Context, chat string) (context.Context, func()) {
	scope := &historyScope{store: s, chat: chat}
	scope.active.Store(true)
	return context.WithValue(ctx, historyScopeKey{}, scope), func() { scope.active.Store(false) }
}

func (s *Store) acquireHistoryRead(ctx context.Context, chat string) (func(), error) {
	if scope, ok := ctx.Value(historyScopeKey{}).(*historyScope); ok {
		if !scope.active.Load() || scope.store != s || scope.chat != chat {
			return nil, ErrInvalid
		}
		return func() {}, ctx.Err()
	}
	release := switchLocks.Lock(s.root + "\x00" + chat)
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}
