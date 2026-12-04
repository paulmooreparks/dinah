package sessionhost

import (
	"context"
	"sync"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/bus"
	"studio/internal/bushost"
)

func TestProviderPromptStatusDirectAndBusResponseBarrier(t *testing.T) {
	for _, fromBus := range []bool{false, true} {
		name := "direct"
		if fromBus {
			name = "bus"
		}
		t.Run(name, func(t *testing.T) {
			turns, c := turnFixture()
			c.ReleaseWork()
			entered, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			t.Cleanup(func() {
				once.Do(func() { close(release) })
				if !turns.Close(5 * time.Second) {
					t.Error("provider runner did not join")
				}
			})
			turns.host.Call = func(_ Connection, method string, _ any, out any) error {
				if method != "session/prompt" {
					t.Errorf("unexpected method %s", method)
				}
				close(entered)
				<-release
				out.(*acp.PromptResult).StopReason = "end_turn"
				return nil
			}
			if fromBus {
				service := bushost.New(bushost.Options{State: t.TempDir()})
				defer service.CloseHandle()
				b, err := service.Bus()
				if err != nil {
					t.Fatal(err)
				}
				row, err := b.RegisterSession(t.Context(), "bus-chat", t.TempDir(), "Invented recipient")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = b.Send(t.Context(), bus.Sender{}, row.Address(), "Invented action request", nil, 0); err != nil {
					t.Fatal(err)
				}
				var mu sync.Mutex
				var runtime Runtime
				owner := NewBusChats(&mu, &runtime, BusChatsHost{
					HoldingTurns: func() error { return nil }, AgentPerson: func() string { return "Person" },
					BusPictures: func(*Conversation, []bus.Message) ([]Attachment, string) { return nil, "" },
					PreparePrompt: func(s *Conversation, text string, _ []Attachment) (Prompt, error) {
						if !s.Working() {
							t.Error("bus preparation lacks work claim")
						}
						return NewPrompt(text, nil), nil
					},
					TurnIO: func() *TurnIO { return turns }, Emit: func(string, any) {},
					Log: func(string, string, ...any) {},
				})
				owner.Ring(context.Background(), b, c)
			} else {
				p := NewPrompt("Invented direct request", nil)
				ready, queued, _ := c.AdmitSend(p)
				if !ready || queued {
					t.Fatal("direct prompt not admitted")
				}
				turns.start(c, &p)
			}
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("provider did not receive prompt")
			}
			h, _, _ := handlerFixture(t)
			h.host.LookupConversation = func(string) *Conversation { return c }
			for _, update := range []string{
				`{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"Invented thought"}}`,
				`{"sessionUpdate":"tool_call","toolCallId":"edit","title":"Edit invented file","status":"in_progress"}`,
				`{"sessionUpdate":"tool_call_update","toolCallId":"edit","status":"completed"}`,
				`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Invented answer"}}`,
			} {
				notifyHandler(h, update)
				c.ReleaseWork() // An earlier mutable reservation cannot end the outstanding prompt.
				if !c.Working() || !c.Info().Working || !c.State().WorkActivity().Busy() {
					t.Fatal("outstanding prompt lost shared working fact")
				}
			}
			once.Do(func() { close(release) })
			if !turns.Close(5 * time.Second) {
				t.Fatal("terminal response did not join")
			}
			if c.Working() || c.Info().Working || c.State().WorkActivity().Busy() {
				t.Fatal("terminal response retained working fact")
			}
			notifyHandler(h, `{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"Invented notification outside prompt"}}`)
			if c.Working() || c.State().WorkActivity().Busy() {
				t.Fatal("standalone notification started work")
			}
		})
	}
}
