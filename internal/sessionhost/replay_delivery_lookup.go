package sessionhost

import (
	"hash/maphash"
	"unicode"
	"unicode/utf8"
)

// A lookup belongs to the saved baseline of one replay. It keeps positions,
// never normalized copies of prompt payloads. Hash collisions retain every
// candidate in saved order and are resolved by an exact word comparison.
type replayDeliveryLookup struct {
	source *Transcript
	rows   int
	groups map[uint64][]deliveryGroupSpan
	hash   func(replayPromptWords) uint64
}
type deliveryGroupSpan struct{ start, end int }

type replayPromptWords struct {
	text  string
	group []ConversationMessage
}

func (w *replayPromptWords) next() (string, bool) {
	for {
		for len(w.text) > 0 {
			r, n := utf8.DecodeRuneInString(w.text)
			if !unicode.IsSpace(r) {
				break
			}
			w.text = w.text[n:]
		}
		if w.text != "" {
			end := 0
			for end < len(w.text) {
				r, n := utf8.DecodeRuneInString(w.text[end:])
				if unicode.IsSpace(r) {
					break
				}
				end += n
			}
			word := w.text[:end]
			w.text = w.text[end:]
			return word, true
		}
		if len(w.group) == 0 {
			return "", false
		}
		message := w.group[0]
		w.group = w.group[1:]
		w.text, _ = promptPart(message)
	}
}
func sameReplayPrompt(a, b replayPromptWords) bool {
	for {
		aw, aok := a.next()
		bw, bok := b.next()
		if aok != bok || aw != bw {
			return false
		}
		if !aok {
			return true
		}
	}
}
func newReplayDeliveryLookup(source *Transcript, hash func(replayPromptWords) uint64) *replayDeliveryLookup {
	if hash == nil {
		seed := maphash.MakeSeed()
		hash = func(words replayPromptWords) uint64 {
			var h maphash.Hash
			h.SetSeed(seed)
			first := true
			for word, ok := words.next(); ok; word, ok = words.next() {
				if !first {
					h.WriteString(" ")
				}
				h.WriteString(word)
				first = false
			}
			return h.Sum64()
		}
	}
	lookup := &replayDeliveryLookup{source: source, rows: len(source.Messages), hash: hash}
	for i := 0; i < len(source.Messages); {
		if source.Messages[i].Role != "you" && source.Messages[i].Role != deliveredRole {
			i++
			continue
		}
		start := i
		delivered := false
		for i < len(source.Messages) && (source.Messages[i].Role == "you" || source.Messages[i].Role == deliveredRole) {
			if source.Messages[i].Role == deliveredRole {
				if _, ok := promptPart(source.Messages[i]); ok {
					delivered = true
				}
			}
			i++
		}
		if !delivered {
			continue
		}
		if lookup.groups == nil {
			lookup.groups = make(map[uint64][]deliveryGroupSpan)
		}
		key := hash(replayPromptWords{group: source.Messages[start:i]})
		lookup.groups[key] = append(lookup.groups[key], deliveryGroupSpan{start, i})
	}
	return lookup
}
func (lookup *replayDeliveryLookup) find(text string) []ConversationMessage {
	if len(lookup.groups) == 0 {
		return nil
	}
	words := replayPromptWords{text: text}
	for _, span := range lookup.groups[lookup.hash(words)] {
		group := lookup.source.Messages[span.start:span.end]
		if sameReplayPrompt(words, replayPromptWords{group: group}) {
			return group
		}
	}
	return nil
}
func (h *History) replayDeliveredGroup(text string) []ConversationMessage {
	lookup := h.deliveryLookup
	if lookup == nil || lookup.source != h.saved || lookup.rows != len(h.saved.Messages) {
		lookup = newReplayDeliveryLookup(h.saved, nil)
		h.deliveryLookup = lookup
	}
	return lookup.find(text)
}
