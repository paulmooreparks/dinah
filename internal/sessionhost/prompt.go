package sessionhost

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"studio/internal/acp"
)

//go:embed prompt.go
var PromptSource []byte

// Prompt is immutable input plus an optional private reply identity. Copies
// retain that identity, including when steering falls back to a later turn.
type Prompt struct {
	text, label       string
	blocks            []acp.ContentBlock
	delivered         []ConversationMessage
	pictures          []Attachment
	late              bool
	ledgerID, steerID int64
	reply             *reply
	// qid is the message's own id while it is queued, made when it first is, and
	// kept when it is carried to another chat (queue_store.go).
	qid       string
	leadCopy  *LeadCopyIntent
	ownedCall func(Connection, acp.PromptParams, any) error
}

// LeadCopyIntent travels with an accepted person prompt until it is recorded.
// An empty route represents a person submission with no eligible lead.
type LeadCopyIntent struct {
	Group     string `json:"group"`
	Lead      string `json:"lead"`
	LeadTitle string `json:"leadTitle"`
	Member    string `json:"member"`
	Wrote     string `json:"wrote"`
}

func (p Prompt) WithLeadCopy(intent *LeadCopyIntent) Prompt {
	p.leadCopy = nil
	if intent != nil {
		cloned := *intent
		p.leadCopy = &cloned
	}
	return p
}
func (p Prompt) LeadCopy() *LeadCopyIntent {
	if p.leadCopy == nil {
		return nil
	}
	cloned := *p.leadCopy
	return &cloned
}

type reply struct {
	stored   *foundationReply
	progress *AskProgress
	mu       *sync.Mutex
	ctx      context.Context
	words    strings.Builder
	done     chan struct{}
	once     sync.Once
	end      End
}

// AskProgress records this question's admission into a turn, not whether the
// target happens to be busy with some other work.
type AskProgress struct{ state atomic.Uint32 }
type askProgressKey struct{}

func WithAskProgress(ctx context.Context, p *AskProgress) context.Context {
	return context.WithValue(ctx, askProgressKey{}, p)
}

func (p *AskProgress) DeadlineText(title string) string {
	switch p.state.Load() {
	case 1:
		return fmt.Sprintf("At the deadline, the chat %q was still working on this request and had not answered. This request will not deliver a later answer.", title)
	case 2:
		return fmt.Sprintf("The chat %q finished its turn, but its answer was not returned within the deadline. This request will not deliver a later answer.", title)
	default:
		return fmt.Sprintf("Timeout: the chat %q had not taken this request into a turn when the deadline was checked. The queued request is withdrawn. This request will not deliver a later answer.", title)
	}
}

func (p Prompt) markStartedLocked() {
	if p.reply != nil && p.reply.progress != nil {
		p.reply.progress.state.CompareAndSwap(0, 1)
	}
}

// End is a completed turn's result.
type End struct {
	StopReason string
	Err        error
}

// Stored is the prompt as the queue file keeps it. A prompt that is a waiting
// question has no stored form, since its asker's wait does not outlive the process.
func (p Prompt) Stored() (StoredPrompt, bool) {
	if p.reply != nil {
		return StoredPrompt{}, false
	}
	return StoredPrompt{ID: p.qid, Text: p.text, Label: p.label, Blocks: copyContent(p.blocks), Delivered: copyMessages(p.delivered),
		Pictures: copyAttachments(p.pictures), Late: p.late, LedgerID: p.ledgerID, SteerID: p.steerID, LeadCopy: p.LeadCopy()}, true
}

// PromptFromStored is the prompt a queue file's entry was made from.
func PromptFromStored(s StoredPrompt) Prompt {
	return Prompt{text: s.Text, label: s.Label, blocks: copyContent(s.Blocks), delivered: copyMessages(s.Delivered), pictures: copyAttachments(s.Pictures),
		late: s.Late, ledgerID: s.LedgerID, steerID: s.SteerID, qid: s.ID}.WithLeadCopy(s.LeadCopy)
}

func NewPrompt(text string, blocks []acp.ContentBlock) Prompt {
	return Prompt{text: text, blocks: copyContent(blocks)}
}
func (p Prompt) Text() string  { return p.text }
func (p Prompt) Label() string { return p.label }
func (p Prompt) WithBlocks(blocks []acp.ContentBlock) Prompt {
	p.blocks = copyContent(blocks)
	return p
}
func (p Prompt) Blocks() []acp.ContentBlock       { return copyContent(p.blocks) }
func (p Prompt) Delivered() []ConversationMessage { return copyMessages(p.delivered) }
func (p Prompt) Pictures() []Attachment           { return copyAttachments(p.pictures) }
func (p Prompt) Asked() bool                      { return p.reply != nil }
func (p Prompt) Late() bool                       { return p.late }
func (p Prompt) LedgerID() int64                  { return p.ledgerID }
func (p Prompt) SteerID() int64                   { return p.steerID }
func (p Prompt) WithSteering(id, ledgerID int64) Prompt {
	p.steerID, p.ledgerID = id, ledgerID
	return p
}
func (p Prompt) WithLabel(label string) Prompt { p.label = label; return p }
func (p Prompt) WithDelivery(label string, delivered []ConversationMessage, pictures []Attachment) Prompt {
	p.label, p.delivered, p.pictures = label, copyMessages(delivered), copyAttachments(pictures)
	return p
}
func (p Prompt) AsLateSteer(id, ledgerID int64) Prompt {
	if p.label == "" {
		p.label = "You, steering"
	}
	p.late, p.steerID, p.ledgerID = true, id, ledgerID
	return p
}

// WithReply binds capture to the conversation's existing mutex before the
// prompt is published. The mutex is never copied or exposed by this package.
func (p Prompt) WithReply(ctx context.Context, mu *sync.Mutex) Prompt {
	p.reply = &reply{mu: mu, ctx: ctx, done: make(chan struct{})}
	p.reply.progress, _ = ctx.Value(askProgressKey{}).(*AskProgress)
	return p
}
func (p Prompt) Cancelled() bool             { return p.reply != nil && p.reply.ctx.Err() != nil }
func (p Prompt) SameReply(other Prompt) bool { return p.reply == other.reply }

// Capture operations require the constructor-injected session mutex. These
// temporary Locked adapters disappear with the adjacent session state.
func (p Prompt) resetCaptureLocked() {
	if p.reply != nil {
		if p.reply.stored != nil {
			p.reply.stored.reset()
			return
		}
		p.reply.words.Reset()
	}
}
func (p Prompt) appendCaptureLocked(text string) {
	if p.reply != nil {
		if p.reply.stored != nil {
			return
		}
		p.reply.words.WriteString(text)
	}
}

// Resolve is idempotent and must be called after releasing session and
// steering locks. It does not alter capture or cancel the prompt's context.
func (p Prompt) Resolve(end End) {
	if p.reply != nil {
		if p.reply.progress != nil && p.reply.progress.state.Load() == 1 {
			p.reply.progress.state.Store(2)
		}
		p.reply.once.Do(func() { p.reply.end = end; close(p.reply.done) })
	}
}
func (p Prompt) Wait(ctx context.Context) (string, End, bool) {
	select {
	case <-p.reply.done:
		p.reply.mu.Lock()
		if p.reply.stored != nil {
			snapshot := *p.reply.stored
			end := p.reply.end
			p.reply.mu.Unlock()
			if end.Err != nil {
				return "", end, true
			}
			words, err := snapshot.read(ctx, end.StopReason)
			if err != nil {
				end = End{StopReason: "error", Err: err}
			}
			return words, end, true
		}
		words := p.reply.words.String()
		p.reply.mu.Unlock()
		return words, p.reply.end, true
	case <-ctx.Done():
		return "", End{StopReason: "error", Err: ctx.Err()}, false
	}
}

// capture returns an opaque identity only when this prompt captures a reply.
func (p Prompt) capture() *Prompt {
	if p.reply == nil {
		return nil
	}
	return &p
}
