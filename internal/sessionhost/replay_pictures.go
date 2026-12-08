package sessionhost

import "studio/internal/acp"

// A native turn/item pair identifies the prompt when the provider supplies it.
// Older transcripts can only identify occurrences by their session, text and
// position in the ordered prompt stream.
type replayPromptKey struct {
	provider, session, turn, item, text string
}

func promptKey(m ConversationMessage) replayPromptKey {
	k := replayPromptKey{provider: m.Provider, session: m.SessionID, turn: m.TurnID, item: m.ItemID}
	if k.item == "" {
		k.text = m.Text
	}
	return k
}

// Keep every saved occurrence in its recorded position. Replay sometimes sends
// just a subset of those pictures, or the same image more than once.
func mergePromptPictures(saved, replay []acp.ContentBlock) []acp.ContentBlock {
	if len(replay) == 0 {
		return saved
	}
	type picture struct{ mime, data string }
	count := make(map[picture]int, len(saved))
	for _, b := range saved {
		count[picture{b.MimeType, b.Data}]++
	}
	for _, b := range replay {
		key := picture{b.MimeType, b.Data}
		if count[key] > 0 {
			count[key]--
		} else {
			saved = append(saved, b)
		}
	}
	return saved
}

// reconcilePromptPictures runs before either transcript is discarded. An
// omitted pictured prompt stays a separate original row. In particular, if a
// replay contains fewer equal-text prompts we cannot identify which survived.
func (h *History) reconcilePromptPictures(replace bool) {
	saved, replay := h.saved.Messages, h.replay.Messages
	hasPictures := func(rows []ConversationMessage) bool {
		for _, m := range rows {
			if m.Role == "you" && len(m.Images) != 0 {
				return true
			}
		}
		return false
	}
	if !hasPictures(saved) && !hasPictures(replay) {
		return
	}
	positions := make(map[replayPromptKey][]int)
	for i, m := range replay {
		if m.Role == "you" {
			k := promptKey(m)
			positions[k] = append(positions[k], i)
		}
	}
	counts := make(map[replayPromptKey]int)
	for _, m := range saved {
		if m.Role == "you" {
			counts[promptKey(m)]++
		}
	}
	// Insert omitted originals after the last proved prompt and before later
	// replay rows. Keep the original order within each insertion.
	after := 0
	inserts := make(map[int][]ConversationMessage)
	for i, m := range saved {
		if m.Role != "you" {
			continue
		}
		k := promptKey(m)
		found := positions[k]
		if len(found) != 0 && counts[k] == len(found) && found[0] >= after {
			j := found[0]
			counts[k]--
			positions[k] = found[1:]
			after = j + 1
			if len(m.Images) != 0 || len(replay[j].Images) != 0 {
				merged := mergePromptPictures(m.Images, replay[j].Images)
				if replace {
					replay[j].Images = merged
				} else {
					saved[i].Images = merged
				}
			}
		} else if replace && len(m.Images) != 0 {
			inserts[after] = append(inserts[after], m)
		}
	}
	if len(inserts) == 0 {
		return
	}
	shifted := make([]int, len(replay))
	rows := make([]ConversationMessage, 0, len(replay)+len(inserts))
	for i, m := range replay {
		rows = append(rows, inserts[i]...)
		shifted[i] = len(rows)
		rows = append(rows, m)
	}
	h.replay.Messages = append(rows, inserts[len(replay)]...)
	for _, tool := range h.tools[h.replay] {
		tool.index, tool.last = shifted[tool.index], shifted[tool.last]
	}
}
