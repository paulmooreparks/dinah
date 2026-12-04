package sessionhost

import (
	"context"
	"errors"
	"testing"
	"time"

	"studio/internal/acp"
)

func TestPromptStatusRPCBoundary(t *testing.T) {
	for _, outcome := range []string{"success", "transport-error", "cancelled"} {
		t.Run(outcome, func(t *testing.T) {
			turns, c := turnFixture()
			prep, allowPrep := make(chan struct{}), make(chan struct{})
			rpc, allowResponse := make(chan struct{}), make(chan struct{})
			after, allowFinish := make(chan struct{}), make(chan struct{})
			turns.host.BeforeNativePrompt = func(context.Context, *Conversation) error { close(prep); <-allowPrep; return nil }
			turns.host.Call = func(_ Connection, _ string, _ any, out any) error {
				close(rpc)
				<-allowResponse
				if outcome == "transport-error" {
					return errors.New("invented transport failure")
				}
				out.(*acp.PromptResult).StopReason = "end_turn"
				if outcome == "cancelled" {
					out.(*acp.PromptResult).StopReason = "cancelled"
				}
				return nil
			}
			turns.host.AfterNativePrompt = func(_ *Conversation, err error) error { close(after); <-allowFinish; return nil }
			p := NewPrompt("Invented request", nil)
			turns.start(c, &p)
			<-prep
			if c.ObserveStatus().State.Working || c.InfoVersioned().Working {
				t.Error("preparation reported Working")
			}
			close(allowPrep)
			<-rpc
			if !c.ObserveStatus().State.Working || !c.InfoVersioned().Working {
				t.Error("outstanding RPC reported Idle")
			}
			during := c.ObserveStatus()
			close(allowResponse)
			<-after
			if c.ObserveStatus().State.Working || c.InfoVersioned().Working {
				t.Error("post-response finalization reported Working")
			}
			if !c.Working() {
				t.Error("display status changed admission lifetime")
			}
			if _, ok := c.RecordStatus(during, &ChatState{Life: LifeOpen, Exec: &ChatExec{State: ExecWorking}}, nil); ok {
				t.Error("terminal response accepted old active projection")
			}
			close(allowFinish)
			if !turns.Close(5 * time.Second) {
				t.Fatal("runner did not complete")
			}
		})
	}
}

func TestPromptStatusStaleCompletionAndProjection(t *testing.T) {
	_, c := turnFixture()
	oldEnd := c.BeginPromptStatus()
	old := c.ObserveStatus()
	release := c.WriteNativeAttachment()
	c.ActivateNativeAttachment(NativeAttachment{Provider: "codex", NativeID: "invented-target", ProviderSessionID: "target", Generation: 2})
	release()
	if c.ObserveStatus().State.Working {
		t.Fatal("old request leaked into new attachment")
	}
	end := c.BeginPromptStatus()
	oldEnd()
	if !c.ObserveStatus().State.Working {
		t.Fatal("stale completion ended current request")
	}
	if _, ok := c.RecordStatus(old, &ChatState{Life: LifeOpen, Exec: &ChatExec{State: ExecIdle}}, nil); ok {
		t.Fatal("old attachment projection accepted")
	}
	current := c.ObserveStatus()
	if _, ok := c.RecordStatus(current, &ChatState{Life: LifeOpen, Exec: &ChatExec{State: ExecWorking}}, nil); !ok {
		t.Fatal("current projection rejected")
	}
	end()
	info := c.InfoVersioned()
	if info.Working || info.State.Exec.State != ExecIdle {
		t.Fatal("cached active projection survived terminal response")
	}
	endAgain := c.BeginPromptStatus()
	end()
	if !c.ObserveStatus().State.Working {
		t.Fatal("duplicate completion ended later request")
	}
	endAgain()
}
