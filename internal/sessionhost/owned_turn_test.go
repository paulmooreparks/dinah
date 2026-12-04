package sessionhost

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/acp"
)

type ownedPromptPeer struct {
	Connection
	entered chan struct{}
	release chan struct{}
	cancels atomic.Int32
	prompts atomic.Int32
}

type reboundOwnedPeer struct {
	*ownedPromptPeer
	blocks chan []acp.ContentBlock
}

func (p *reboundOwnedPeer) PromptWithDispatch(ctx context.Context, params acp.PromptParams, out any, dispatched func()) error {
	p.blocks <- params.Prompt
	return p.ownedPromptPeer.PromptWithDispatch(ctx, params, out, dispatched)
}

func TestOwnedTurnRebindKeepsReplyAndCancellation(t *testing.T) {
	for _, cancelTurn := range []bool{false, true} {
		t.Run(map[bool]string{false: "terminal", true: "cancel"}[cancelTurn], func(t *testing.T) {
			runner, chat := turnFixture()
			chat.ReleaseWork()
			peer := &reboundOwnedPeer{
				ownedPromptPeer: &ownedPromptPeer{Connection: runner.host.SessionConnection(chat), entered: make(chan struct{}), release: make(chan struct{})},
				blocks:          make(chan []acp.ContentBlock, 1),
			}
			runner.host.SessionConnection = func(*Conversation) Connection { return peer }
			runner.host.ResolveContinuation = func(id string) (string, error) { return id, nil }
			runner.host.MakePrompt = func(_ *Conversation, text string, _ *DocRef, _ []Attachment) (Prompt, error) {
				return NewPrompt(text, []acp.ContentBlock{{Type: "text", Text: "before rebind"}}), nil
			}
			runner.host.RebindPrompt = func(_ *Conversation, p Prompt) (Prompt, error) {
				return p.WithBlocks([]acp.ContentBlock{{Type: "text", Text: "current attachment"}}), nil
			}
			runner.host.CancelQuestions = func(string) {}
			stop := make(chan struct{})
			done := make(chan End, 1)
			go func() {
				_, end := runner.TakeTurnStoppable(context.Background(), stop, chat, "owned", "Task", func() error { return nil })
				done <- end
			}()
			select {
			case <-peer.entered:
			case <-time.After(2 * time.Second):
				t.Fatal("rebound prompt did not dispatch")
			}
			blocks := <-peer.blocks
			if len(blocks) == 0 || blocks[0].Text != "current attachment" {
				t.Fatal("dispatch did not use rebound blocks", blocks)
			}
			if cancelTurn {
				close(stop)
			} else {
				close(peer.release)
			}
			select {
			case end := <-done:
				if end.Err != nil || end.StopReason != "cancelled" {
					t.Fatal("rebound reply did not settle", end)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("rebound reply or cancellation did not join")
			}
			if !runner.Close(time.Second) || chat.Working() || peer.prompts.Load() != 1 {
				t.Fatal("owned rebound turn did not drain")
			}
			wantCancels := int32(0)
			if cancelTurn {
				wantCancels = 1
			}
			if peer.cancels.Load() != wantCancels {
				t.Fatal("cancellation affected another prompt", peer.cancels.Load())
			}
		})
	}
}

func (p *ownedPromptPeer) PromptWithDispatch(_ context.Context, params acp.PromptParams, out any, dispatched func()) error {
	p.prompts.Add(1)
	dispatched()
	close(p.entered)
	<-p.release
	return acp.Result(acp.PromptResult{StopReason: "cancelled"}, out)
}

func (p *ownedPromptPeer) Notify(method string, params any) error {
	if method == "session/cancel" {
		p.cancels.Add(1)
		close(p.release)
	}
	return nil
}

func TestOwnedTurnRefusesBusyAndCancelsOnlyItsDispatchedPrompt(t *testing.T) {
	io, chat := turnFixture()
	peer := &ownedPromptPeer{Connection: io.host.SessionConnection(chat), entered: make(chan struct{}), release: make(chan struct{})}
	io.host.SessionConnection = func(*Conversation) Connection { return peer }
	io.host.ResolveContinuation = func(id string) (string, error) { return id, nil }
	io.host.MakePrompt = func(_ *Conversation, text string, _ *DocRef, _ []Attachment) (Prompt, error) {
		return NewPrompt(text, []acp.ContentBlock{{Type: "text", Text: text}}), nil
	}
	io.host.CancelQuestions = func(string) {}
	if _, end := io.TakeTurn(context.Background(), chat, "busy", "Task", func() error { return nil }); !errors.Is(end.Err, ErrOwnedTurnBusy) {
		t.Fatal(end)
	}
	if peer.prompts.Load() != 0 {
		t.Fatal("busy task dispatched")
	}
	chat.ReleaseWork()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan End, 1)
	go func() { _, end := io.TakeTurn(ctx, chat, "owned", "Task", func() error { return nil }); done <- end }()
	<-peer.entered
	if _, end := io.TakeTurn(context.Background(), chat, "overlap", "Other Task", func() error { return nil }); !errors.Is(end.Err, ErrOwnedTurnBusy) {
		t.Fatal(end)
	}
	cancel()
	<-done
	if !io.Close(time.Second) {
		t.Fatal("owned turn did not join")
	}
	if peer.prompts.Load() != 1 || peer.cancels.Load() != 1 || chat.Working() {
		t.Fatalf("prompts=%d cancels=%d working=%v", peer.prompts.Load(), peer.cancels.Load(), chat.Working())
	}
}

func TestOwnedTurnBuildsPromptAndPersistsBeforeNativeDispatch(t *testing.T) {
	io, chat := turnFixture()
	chat.ReleaseWork()
	peer := &ownedPromptPeer{Connection: io.host.SessionConnection(chat), entered: make(chan struct{}), release: make(chan struct{})}
	io.host.SessionConnection = func(*Conversation) Connection { return peer }
	io.host.ResolveContinuation = func(id string) (string, error) { return id, nil }
	built := false
	io.host.MakePrompt = func(_ *Conversation, text string, _ *DocRef, _ []Attachment) (Prompt, error) {
		built = true
		return NewPrompt(text, nil), nil
	}
	io.host.CancelQuestions = func(string) {}
	failure := errors.New("invented receipt write failure")
	_, end := io.TakeTurn(context.Background(), chat, "task", "Task", func() error { return failure })
	if !built || !errors.Is(end.Err, failure) || peer.prompts.Load() != 0 {
		t.Fatalf("built=%v prompts=%d end=%+v", built, peer.prompts.Load(), end)
	}
	if !io.Close(time.Second) {
		t.Fatal("failed task did not join")
	}
}

func TestStoppableOwnedTurnReturnsTheAgentsCancelledEnd(t *testing.T) {
	io, chat := turnFixture()
	chat.ReleaseWork()
	peer := &ownedPromptPeer{Connection: io.host.SessionConnection(chat), entered: make(chan struct{}), release: make(chan struct{})}
	io.host.SessionConnection = func(*Conversation) Connection { return peer }
	io.host.ResolveContinuation = func(id string) (string, error) { return id, nil }
	io.host.MakePrompt = func(_ *Conversation, text string, _ *DocRef, _ []Attachment) (Prompt, error) {
		return NewPrompt(text, []acp.ContentBlock{{Type: "text", Text: text}}), nil
	}
	io.host.CancelQuestions = func(string) {}
	stop := make(chan struct{})
	done := make(chan End, 1)
	go func() {
		_, end := io.TakeTurnStoppable(context.Background(), stop, chat, "owned", "Task", func() error { return nil })
		done <- end
	}()
	<-peer.entered
	close(stop)
	end := <-done
	if end.Err != nil || end.StopReason != "cancelled" {
		t.Fatalf("a stopped turn: %+v", end)
	}
	if !io.Close(time.Second) {
		t.Fatal("the stopped turn did not join")
	}
	if peer.prompts.Load() != 1 || peer.cancels.Load() != 1 || chat.Working() {
		t.Fatalf("prompts=%d cancels=%d working=%v", peer.prompts.Load(), peer.cancels.Load(), chat.Working())
	}
}
