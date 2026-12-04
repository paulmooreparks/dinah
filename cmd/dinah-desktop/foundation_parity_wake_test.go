package main

import (
	"context"
	"strings"
	"studio/internal/acp"
	"studio/internal/bus"
	"testing"
	"time"
)

type parityWakePeer struct {
	*foundationDispatchPeer
	ordinary chan acp.PromptParams
}

func (p *parityWakePeer) Call(ctx context.Context, method string, params any, out any) error {
	if method == "session/prompt" {
		p.ordinary <- params.(acp.PromptParams)
	}
	return p.foundationDispatchPeer.Call(ctx, method, params, out)
}
func TestFoundationClosedGroupRecipientWakesAndKeepsGroup(t *testing.T) {
	a, s, peer := foundationSwitchApplicationFixture(t)
	normal := make(chan acp.PromptParams, 4)
	wrapped := &parityWakePeer{foundationDispatchPeer: peer, ordinary: normal}
	a.runtime.PutProviderLocked("codex", newTestProvider(wrapped, acp.InitializeResult{AgentCapabilities: acp.AgentCapabilities{LoadSession: true}}))
	a.connectGraceOverride = time.Millisecond
	a.ChatWindows(nil)
	var room bus.Room
	if err := a.busHost().With(func(b *bus.Bus) error {
		recipient, err := b.RegisterSession(t.Context(), s.ID(), s.Cwd(), "Invented recipient")
		if err != nil {
			return err
		}
		sender, err := b.RegisterSession(t.Context(), "window-invented-sender", s.Cwd(), "Invented sender")
		if err != nil {
			return err
		}
		group, groupErr := b.SetLead(t.Context(), sender.ID, recipient.ID)
		if groupErr != nil {
			return groupErr
		}
		room, err = b.Room(t.Context(), group)
		if err != nil {
			return err
		}
		if err = b.EndSession(t.Context(), recipient.ID); err != nil {
			return err
		}
		_, err = b.SendMentioning(t.Context(), bus.Sender{Session: &sender}, "#"+room.Name, "INVENTED CLOSED GROUP REQUEST", nil, 0, []string{recipient.ID})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	a.runtime.RemoveConversationLocked(s.ID())
	close(peer.response)
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if err := a.busHost().With(func(b *bus.Bus) error {
			a.busCoordinator().ConnectWaking(t.Context(), b)
			a.busCoordinator().DeliverRound(t.Context(), b)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		select {
		case p := <-normal:
			found := false
			for _, block := range p.Prompt {
				found = found || strings.Contains(block.Text, "INVENTED CLOSED GROUP REQUEST")
			}
			if !found {
				continue
			}
			if live := a.session(s.ID()); live == nil || live.BusID() != s.ID() {
				t.Fatal("recipient lost stable bus identity")
			}
			if err := a.busHost().With(func(b *bus.Bus) error {
				rooms, err := b.Rooms(t.Context())
				if err != nil {
					return err
				}
				if len(rooms) != 1 || rooms[0].Name != room.Name {
					t.Fatalf("group continuity=%+v", rooms)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			return
		case <-deadline.C:
			t.Fatal("closed group recipient did not receive its addressed request")
		case <-tick.C:
		}
	}
}

func TestFoundationAcceptedDecisionReachesOpenAndClosedAsker(t *testing.T) {
	for _, closed := range []bool{false, true} {
		t.Run(map[bool]string{false: "open-after-handoff", true: "closed-after-handoff"}[closed], func(t *testing.T) {
			a, s, peer := foundationSwitchApplicationFixture(t)
			normal := make(chan acp.PromptParams, 8)
			a.runtime.PutProviderLocked("codex", newTestProvider(&parityWakePeer{foundationDispatchPeer: peer, ordinary: normal}, acp.InitializeResult{AgentCapabilities: acp.AgentCapabilities{LoadSession: true}}))
			a.connectGraceOverride = time.Millisecond
			a.ChatWindows(nil)
			var decision bus.Decision
			if err := a.busHost().With(func(b *bus.Bus) error {
				asker, err := b.RegisterSession(t.Context(), s.ID(), s.Cwd(), "Invented decision asker")
				if err != nil {
					return err
				}
				decision, err = b.AskPerson(t.Context(), asker, bus.AskPersonInput{OperationID: "invented-decision", Questions: []bus.PersonQuestion{{Number: 1, Text: "Continue the invented task?", Recommendation: "INVENTED ACCEPTED DECISION"}}})
				return err
			}); err != nil {
				t.Fatal(err)
			}
			close(peer.response)
			preview, err := a.PreviewSessionContinuation(s.ID(), "codex")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = a.ContinueSessionWithProvider(s.ID(), "codex", preview.Revision); err != nil {
				t.Fatal(err)
			}
			// Wait for the owned handoff to finish before the person answers.
			deadline := time.Now().Add(5 * time.Second)
			for a.session(s.ID()).State().Working {
				if time.Now().After(deadline) {
					t.Fatal("invented handoff did not finish")
				}
				time.Sleep(time.Millisecond)
			}
			if closed {
				a.runtime.RemoveConversationLocked(s.ID())
				if err := a.busHost().With(func(b *bus.Bus) error { return b.EndSession(t.Context(), s.ID()) }); err != nil {
					t.Fatal(err)
				}
			}
			receipt, err := a.AnswerDecision(bus.AnswerDecisionInput{OperationID: "invented-acceptance", ID: decision.ID, Revision: decision.Revision, Answers: []bus.DecisionAnswer{{Number: 1, AsRecommended: true}}})
			if err != nil || receipt.State != "committed" || !receipt.Closed {
				t.Fatalf("answer=%+v error=%v", receipt, err)
			}
			deadline = time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				if err := a.busHost().With(func(b *bus.Bus) error {
					a.busCoordinator().ConnectWaking(t.Context(), b)
					a.busCoordinator().DeliverRound(t.Context(), b)
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				select {
				case prompt := <-normal:
					for _, block := range prompt.Prompt {
						if strings.Contains(block.Text, "INVENTED ACCEPTED DECISION") {
							return
						}
					}
				case <-time.After(10 * time.Millisecond):
				}
			}
			t.Fatal("saved acceptance did not reach its original asker")
		})
	}
}
