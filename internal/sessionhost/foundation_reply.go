package sessionhost

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"studio/internal/foundation"
	"unicode"
	"unicode/utf8"
)

//go:embed foundation_reply.go
var FoundationReplySource []byte

type replyBudgetKey struct{}
type ReplyBudget func(stopReason string) (int64, error)

// WithReplyBudget supplies the existing encoded result envelope's remaining size.
func WithReplyBudget(ctx context.Context, budget ReplyBudget) context.Context {
	return context.WithValue(ctx, replyBudgetKey{}, budget)
}

func jsonRuneBytes(r rune) int64 {
	switch r {
	case '"', '\\', '\b', '\f', '\n', '\r', '\t':
		return 2
	case '<', '>', '&', '\u2028', '\u2029':
		return 6
	}
	if r < 0x20 {
		return 6
	}
	return int64(utf8.RuneLen(r))
}

// JSONStringContentBytes counts encoding/json's escaped UTF-8 string content.
func JSONStringContentBytes(text string, limit int64) (int64, error) {
	var size int64
	for _, r := range text {
		size += jsonRuneBytes(r)
		if size > limit {
			return 0, errors.New("applet JSON exceeds 1 MB")
		}
	}
	return size, nil
}

type foundationReplyReference struct {
	foundation.MessageKey
	session    string
	generation int64
	turn       uint64
	start, end int64
	raw        string
	err        error
}

type foundationReply struct {
	store         *foundation.Store
	chat, session string
	generation    int64
	turn          uint64
	first, last   int64
	start, end    int64
	err           error
	budget        ReplyBudget
}

func newFoundationReply(store *foundation.Store, chat, session string, generation int64, ctx context.Context) *foundationReply {
	budget, _ := ctx.Value(replyBudgetKey{}).(ReplyBudget)
	return &foundationReply{store: store, chat: chat, session: session, generation: generation, budget: budget}
}
func (r *foundationReply) reset() { r.first, r.last, r.start, r.end = 0, 0, 0, 0; r.err = nil }
func (r *foundationReply) append(ref *foundationReplyReference) {
	if ref.err != nil {
		r.err = ref.err
		return
	}
	if ref.Seq == 0 {
		return
	}
	if ref.ChatID != r.chat || ref.session != r.session || ref.generation != r.generation || ref.turn != r.turn || ref.end < ref.start {
		r.err = errors.New("reply capture identity mismatch")
		return
	}
	if r.last != 0 && (ref.Seq < r.last || ref.Seq == r.last && ref.start != r.end) {
		r.err = errors.New("reply capture range mismatch")
		return
	}
	if r.first == 0 {
		r.first, r.start = ref.Seq, ref.start
	}
	r.last, r.end = ref.Seq, ref.end
}
func (c *Conversation) appendReplyReference(ref *foundationReplyReference) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, p := range []*Prompt{c.turns.capture, c.turns.askedSteer} {
		if p != nil && p.reply != nil && p.reply.stored != nil {
			p.reply.stored.append(ref)
		}
	}
}
func (c *Conversation) foundationReplyState() (bool, uint64, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.turns.capture != nil || c.turns.askedSteer != nil, c.turns.generation, c.foundationGeneration
}

func (r *foundationReply) stream(ctx context.Context, sink io.Writer) error {
	if r.err != nil {
		return r.err
	}
	if r.first == 0 {
		return nil
	}
	chat, err := r.store.Chat(ctx, r.chat)
	if err != nil {
		return err
	}
	if chat.Generation != r.generation || chat.ActiveSessionID != r.session {
		return errors.New("reply provider attachment changed")
	}
	return r.store.WalkMessageRange(ctx, r.chat, r.first-1, r.last, func(m foundation.Message) error {
		if m.Role != "agent" || m.SessionID != r.session {
			return nil
		}
		var meta struct {
			HostTurn uint64 `json:"hostTurn"`
		}
		if err := json.Unmarshal(m.Metadata, &meta); err != nil {
			return err
		}
		if meta.HostTurn != r.turn {
			return nil
		}
		offset := int64(0)
		if m.Seq == r.first {
			offset = r.start
		}
		for {
			if m.Seq == r.last && offset >= r.end {
				return nil
			}
			part, err := r.store.ReadText(ctx, m.MessageKey, "ask_reply", offset)
			if err != nil {
				return err
			}
			text := part.Text
			if m.Seq == r.last && int64(len(text)) > r.end-offset {
				text = text[:r.end-offset]
			}
			if _, err = io.WriteString(sink, text); err != nil {
				return err
			}
			if part.Done || m.Seq == r.last && part.Next >= r.end {
				return nil
			}
			offset = part.Next
		}
	})
}

type replyCounter struct{ limit, encoded, pending, position, first, last int64 }

func (c *replyCounter) Write(p []byte) (int, error) {
	for _, r := range string(p) {
		width := int64(utf8.RuneLen(r))
		escaped := jsonRuneBytes(r)
		if unicode.IsSpace(r) {
			if c.first >= 0 {
				c.pending += escaped
			}
		} else {
			if c.first < 0 {
				c.first = c.position
			}
			c.encoded += c.pending + escaped
			c.pending = 0
			c.last = c.position + width
			if c.encoded > c.limit {
				return 0, errors.New("applet JSON exceeds 1 MB")
			}
		}
		c.position += width
	}
	return len(p), nil
}

var errReplyComplete = errors.New("reply range complete")

type replyCollector struct {
	skip, left int64
	body       strings.Builder
}

func (c *replyCollector) Write(p []byte) (int, error) {
	size := len(p)
	if c.skip > 0 {
		n := min(c.skip, int64(len(p)))
		p = p[n:]
		c.skip -= n
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	c.body.Write(p)
	c.left -= int64(len(p))
	if c.left == 0 {
		return size, errReplyComplete
	}
	return size, nil
}
func (r *foundationReply) read(ctx context.Context, stopReason string) (string, error) {
	if r.budget == nil {
		return "", errors.New("a bounded ask-result contract is required")
	}
	limit, err := r.budget(stopReason)
	if err != nil {
		return "", err
	}
	if limit < 0 {
		return "", errors.New("applet JSON exceeds 1 MB")
	}
	count := &replyCounter{limit: limit, first: -1}
	if err = r.stream(ctx, count); err != nil {
		return "", err
	}
	if count.first < 0 {
		return "", nil
	}
	collect := &replyCollector{skip: count.first, left: count.last - count.first}
	if err = r.stream(ctx, collect); err != nil && !errors.Is(err, errReplyComplete) {
		return "", err
	}
	if collect.left != 0 {
		return "", errors.New("reply capture ended before its committed range")
	}
	return collect.body.String(), nil
}
