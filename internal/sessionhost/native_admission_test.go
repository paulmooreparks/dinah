package sessionhost

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/acp"
)

func TestNativeAdmissionCancellationAfterHookBlocksAllDispatch(t *testing.T) {
	for _, owned := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "owned"}[owned], func(t *testing.T) {
			io, c := turnFixture()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			p := c.WithReply(ctx, NewPrompt("invented prompt", nil))
			var prompts atomic.Int32
			io.host.Call = func(Connection, string, any, any) error { prompts.Add(1); return nil }
			if owned {
				p.ownedCall = func(Connection, acp.PromptParams, any) error { prompts.Add(1); return nil }
			}
			entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			io.host.BeforeNativePrompt = func(context.Context, *Conversation) error { close(entered); <-release; return nil }
			go func() { defer close(done); io.Run(c, &p) }()
			<-entered
			cancel()
			close(release)
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("cancelled turn did not join")
			}
			if prompts.Load() != 0 {
				t.Fatal("cancelled pre-write dispatched provider call")
			}
			io.mu.Lock()
			n := len(io.admissions)
			io.mu.Unlock()
			if n != 0 {
				t.Fatal("admission owner retained")
			}
		})
	}
}

func TestNativeAdmissionCleanupOnPanicAndStop(t *testing.T) {
	for _, panicHook := range []bool{false, true} {
		io, c := turnFixture()
		io.host.CancelQuestions = func(string) {}
		entered := make(chan struct{})
		io.host.BeforeNativePrompt = func(ctx context.Context, _ *Conversation) error {
			close(entered)
			if panicHook {
				panic("invented failure")
			}
			<-ctx.Done()
			return ctx.Err()
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer func() { _ = recover() }()
			p := NewPrompt("invented prompt", nil)
			io.Run(c, &p)
		}()
		<-entered
		if !panicHook {
			if err := io.CancelConversation(c); err != nil {
				t.Fatal(err)
			}
		}
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("admission did not join")
		}
		io.mu.Lock()
		n := len(io.admissions)
		io.mu.Unlock()
		if n != 0 {
			t.Fatal("panic or Stop retained admission")
		}
	}
}

func TestNativeAdmissionOwnedContextCancellation(t *testing.T) {
	io, c := turnFixture()
	ctx, cancel := context.WithCancel(context.Background())
	p := c.WithReply(ctx, NewPrompt("invented", nil))
	admission, release := io.nativePromptContext(c, &p)
	defer release()
	cancel()
	if !errors.Is(admission.Err(), context.Canceled) {
		t.Fatal("owned context was lost")
	}
}
