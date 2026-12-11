package main

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"studio/internal/appletcontext"
	"studio/internal/bus"
)

// leadCopyMemberTitle retains the safe title policy without reading unrelated
// Foundation messages. The older transcript path remains for legacy chats.
func (a *App) leadCopyMemberTitle(id string) string {
	var title string
	if a.foundation == nil {
		a.mu.Lock()
		stored := a.chatTitleLocked(id)
		a.mu.Unlock()
		title = a.sessionTitle(id, stored)
	} else {
		if chat, err := a.foundation.Chat(context.Background(), id); err == nil {
			title = chat.Title
			if fromAppletContext(title) {
				title, _ = a.firstFoundationPromptTitle(id)
			}
		}
		title = a.withJudgedTitle(id, title)
	}
	if fromAppletContext(title) {
		return ""
	}
	return title
}

func (a *App) firstFoundationPromptTitle(id string) (string, error) {
	ctx := context.Background()
	refs, err := a.foundation.ReadHistoryPrompts(ctx, id, "", 0, 0, true)
	if err != nil || len(refs) == 0 {
		return "", err
	}
	first := refs[0]
	var filter leadTitleStream
	offset := int64(0)
	for {
		part, err := a.foundation.ReadHistoryTextAtFence(ctx, id, first.MessageKey, first.Fence, "text", offset)
		if err != nil {
			return "", err
		}
		if title, done := filter.feed(part.Text, part.Done); done {
			return title, nil
		}
		if part.Next <= offset {
			return "", errors.New("first prompt title read did not advance")
		}
		offset = part.Next
	}
}

// leadTitleStream follows visibleConversationText's order: stop at an
// instruction heading, remove chat markers, remove turn markers, then redact
// applet contexts. A separate bounded tail per stage handles markers joined
// by an earlier replacement. It consumes only the first original person row
// and stops as soon as titleOf's first nonempty normalized line is determined.
type leadTitleStream struct {
	headingTail                     string
	chatTail, turnTail, contextTail string
	line                            []rune
	space                           bool
}

func (s *leadTitleStream) feed(text string, final bool) (string, bool) {
	text = s.headingTail + text
	stop := -1
	overlap := 0
	for _, heading := range []string{appletContextHeading, continuationContextHeading, standingHeading} {
		overlap = max(overlap, len(heading))
		if at := strings.Index(text, heading); at >= 0 && (stop < 0 || at < stop) {
			stop = at
		}
	}
	if stop >= 0 {
		text = text[:stop]
		final = true
	} else if !final {
		cut := titleRuneCut(text, max(0, len(text)-overlap))
		s.headingTail = text[cut:]
		text = text[:cut]
	}
	// The longest hook marker has 128 payload bytes and its fixed wrapper.
	text = titleReplaceChunk(&s.chatTail, text, final, 128+len("[Dinah chat: ]"), bus.ChatMarkerSpans, "")
	text = titleReplaceChunk(&s.turnTail, text, final, 128+len("[Dinah turn: ]"), bus.TurnMarkerSpans, "")
	text = titleReplaceChunk(&s.contextTail, text, final, appletcontext.MaxTokenBytes, appletcontext.Spans, appletcontext.Redacted)
	for _, r := range text {
		if r == '\n' {
			if len(s.line) > 0 {
				return titleOf(string(s.line)), true
			}
			s.space = false
			continue
		}
		if unicode.IsSpace(r) {
			s.space = len(s.line) > 0
			continue
		}
		if s.space {
			s.line = append(s.line, ' ')
			s.space = false
		}
		s.line = append(s.line, r)
		if len(s.line) > titleLimit {
			return titleOf(string(s.line)), true
		}
	}
	if final {
		return titleOf(string(s.line)), true
	}
	return "", false
}

func titleRuneCut(text string, cut int) int {
	for cut > 0 && cut < len(text) && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return cut
}

// Retain enough input to settle any match that could cross the cut. Each
// stage sees at most one store chunk plus a small tail.
func titleReplaceChunk(tail *string, text string, final bool, overlap int, spans func(string) [][]int, replacement string) string {
	text = *tail + text
	cut := len(text)
	if !final {
		cut = titleRuneCut(text, max(0, len(text)-overlap))
	}
	matches := spans(text)
	for _, m := range matches {
		if m[0] < cut && m[1] > cut {
			cut = m[0]
			break
		}
	}
	var out strings.Builder
	at := 0
	for _, m := range matches {
		if m[1] > cut {
			break
		}
		out.WriteString(text[at:m[0]])
		out.WriteString(replacement)
		at = m[1]
	}
	out.WriteString(text[at:cut])
	*tail = text[cut:]
	return out.String()
}
