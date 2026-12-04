package sessionhost

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

var replayASCIISpace = [utf8.RuneSelf]bool{'\t': true, '\n': true, '\v': true, '\f': true, '\r': true, ' ': true}

// Replay comparison walks projected row groups and their normalized bytes.
// Only an unmatched group is materialized for the existing diagnostic result.
// The result is the first replayed group absent from the saved sequence, or
// true when the saved sequence represents every replayed group in order.
func firstUnrepresented(saved, replayed []ConversationMessage) (ConversationMessage, bool) {
	before, after := replayGroups{messages: saved}, replayGroups{messages: replayed}
	wanted, hasWanted := after.next()
	for group, ok := before.next(); ok && hasWanted; group, ok = before.next() {
		if group.first.Role == wanted.first.Role && sameReplayGroup(group, wanted) {
			wanted, hasWanted = after.next()
		}
	}
	if !hasWanted {
		return ConversationMessage{}, true
	}
	message := wanted.first
	var text strings.Builder
	normalized := newReplayNormalizedBytes(wanted)
	for b, ok := normalized.next(); ok; b, ok = normalized.next() {
		text.WriteByte(b)
	}
	message.Text = text.String()
	return message, false
}

type replayGroup struct {
	first    ConversationMessage
	messages []ConversationMessage
}
type replayGroups struct {
	messages []ConversationMessage
	at       int
}

func replayComparable(message ConversationMessage) (ConversationMessage, bool) {
	if message.Role == deliveredRole {
		prompt, ok := promptPart(message)
		return ConversationMessage{Role: "you", Text: prompt}, ok
	}
	return message, message.Role == "you" || message.Role == "agent" || message.Role == "tool"
}
func (groups *replayGroups) next() (replayGroup, bool) {
	for groups.at < len(groups.messages) {
		start := groups.at
		first, ok := replayComparable(groups.messages[groups.at])
		groups.at++
		if !ok {
			continue
		}
		if first.Role != "tool" {
			for groups.at < len(groups.messages) {
				next, keep := replayComparable(groups.messages[groups.at])
				if keep && next.Role != first.Role {
					break
				}
				groups.at++
			}
		}
		return replayGroup{first: first, messages: groups.messages[start:groups.at]}, true
	}
	return replayGroup{}, false
}

type replayGroupBytes struct {
	messages             []ConversationMessage
	role, text, deferred string
	deferredSet, first   bool
}

func (stream *replayGroupBytes) next() (byte, bool) {
	for stream.text == "" {
		if stream.deferredSet {
			stream.text, stream.deferred, stream.deferredSet = stream.deferred, "", false
			continue
		}
		if len(stream.messages) == 0 {
			return 0, false
		}
		message, ok := replayComparable(stream.messages[0])
		stream.messages = stream.messages[1:]
		if !ok {
			continue
		}
		if !stream.first && stream.role == "you" {
			stream.text, stream.deferred, stream.deferredSet = "\n\n", message.Text, true
		} else {
			stream.text = message.Text
		}
		stream.first = false
	}
	b := stream.text[0]
	stream.text = stream.text[1:]
	return b, true
}

type replayNormalizedBytes struct {
	raw               replayGroupBytes
	look              [utf8.UTFMax]byte
	lookN             int
	output            [utf8.UTFMax]byte
	outputAt, outputN int
	started, gap      bool
}

func newReplayNormalizedBytes(group replayGroup) replayNormalizedBytes {
	return replayNormalizedBytes{raw: replayGroupBytes{messages: group.messages, role: group.first.Role, first: true}}
}

// A UTF-8 sequence may cross agent row boundaries because those rows join
// without a separator. Keep a fixed lookahead so malformed bytes also retain
// the byte-for-byte comparison that strings.Fields previously provided.
func (stream *replayNormalizedBytes) next() (byte, bool) {
	for {
		if stream.outputAt < stream.outputN {
			b := stream.output[stream.outputAt]
			stream.outputAt++
			return b, true
		}
		if stream.lookN == 0 && len(stream.raw.text) > 0 && stream.raw.text[0] < utf8.RuneSelf {
			b := stream.raw.text[0]
			stream.raw.text = stream.raw.text[1:]
			if replayASCIISpace[b] {
				stream.gap = stream.started
				continue
			}
			stream.started = true
			if stream.gap {
				stream.gap = false
				stream.output[0], stream.outputAt, stream.outputN = b, 0, 1
				return ' ', true
			}
			return b, true
		}
		for !utf8.FullRune(stream.look[:stream.lookN]) {
			b, ok := stream.raw.next()
			if !ok {
				break
			}
			stream.look[stream.lookN] = b
			stream.lookN++
		}
		if stream.lookN == 0 {
			return 0, false
		}
		r, width := utf8.DecodeRune(stream.look[:stream.lookN])
		stream.outputN = copy(stream.output[:], stream.look[:width])
		stream.outputAt = 0
		copy(stream.look[:], stream.look[width:stream.lookN])
		stream.lookN -= width
		if unicode.IsSpace(r) {
			stream.outputAt = stream.outputN
			stream.gap = stream.started
			continue
		}
		stream.started = true
		if stream.gap {
			stream.gap = false
			return ' ', true
		}
	}
}
func sameReplayGroup(a, b replayGroup) bool {
	if len(a.messages) == 1 && len(b.messages) == 1 && a.first.Text == b.first.Text {
		return true
	}
	left, right := newReplayNormalizedBytes(a), newReplayNormalizedBytes(b)
	for {
		// Compare ordinary word bytes together, retaining the iterator state
		// machine only at whitespace, row and UTF-8 boundaries.
		if left.outputAt == left.outputN && right.outputAt == right.outputN && left.lookN == 0 && right.lookN == 0 && !left.gap && !right.gap {
			n := 0
			for n < len(left.raw.text) && n < len(right.raw.text) {
				l, r := left.raw.text[n], right.raw.text[n]
				if l >= utf8.RuneSelf || r >= utf8.RuneSelf || replayASCIISpace[l] || replayASCIISpace[r] {
					break
				}
				if l != r {
					return false
				}
				n++
			}
			if n > 0 {
				left.raw.text, right.raw.text = left.raw.text[n:], right.raw.text[n:]
				left.started, right.started = true, true
				continue
			}
		}
		l, lok := left.next()
		r, rok := right.next()
		if lok != rok || l != r {
			return false
		}
		if !lok {
			return true
		}
	}
}
