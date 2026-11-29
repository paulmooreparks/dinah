package applet

import (
	"context"
	_ "embed"
	"sync"
)

//go:embed deadline_notice.go
var DeadlineNoticeSource []byte

// DeadlineNotice lets a native handler describe observed progress when its
// invocation expires. It grants no extra time and supplies no late result.
type DeadlineNotice struct {
	mu   sync.Mutex
	text func() string
}
type deadlineNoticeKey struct{}

func WithDeadlineNotice(ctx context.Context) (context.Context, *DeadlineNotice) {
	n := &DeadlineNotice{}
	return context.WithValue(ctx, deadlineNoticeKey{}, n), n
}

func SetDeadlineNotice(ctx context.Context, text func() string) {
	if n, ok := ctx.Value(deadlineNoticeKey{}).(*DeadlineNotice); ok {
		n.mu.Lock()
		n.text = text
		n.mu.Unlock()
	}
}

func (n *DeadlineNotice) Text() string {
	if n == nil {
		return ""
	}
	n.mu.Lock()
	f := n.text
	n.mu.Unlock()
	if f == nil {
		return ""
	}
	return f()
}
