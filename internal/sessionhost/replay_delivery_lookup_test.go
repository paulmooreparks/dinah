package sessionhost

import (
	"reflect"
	"strings"
	"testing"
)

func TestReplayDeliveryLookupKeepsExactFirstMatchAndCollisions(t *testing.T) {
	messages := []ConversationMessage{
		{Role: "you", Text: "alpha\t"}, {Role: deliveredRole, Delivered: &DeliveredMessage{Prompt: "beta"}}, {Role: "agent"},
		{Role: deliveredRole, Delivered: &DeliveredMessage{Prompt: "other"}}, {Role: "agent"},
		{Role: "you", Text: "alpha"}, {Role: deliveredRole, Delivered: &DeliveredMessage{Prompt: "beta"}}, {Role: "agent"},
		{Role: deliveredRole, Delivered: &DeliveredMessage{Prompt: " \t"}}, {Role: "agent"},
		{Role: "you", Text: "no delivery prompt"}, {Role: deliveredRole},
	}
	source := &Transcript{Messages: messages}
	for _, hash := range []func(replayPromptWords) uint64{nil, func(replayPromptWords) uint64 { return 1 }} {
		lookup := newReplayDeliveryLookup(source, hash)
		for _, tc := range []struct {
			text         string
			start, count int
		}{
			{"alpha beta", 0, 2}, {"\u2003alpha\u00a0beta\u0085", 0, 2}, {"other", 3, 1}, {"", 8, 1}, {"\t\n", 8, 1}, {"Other", -1, 0}, {"no delivery prompt", -1, 0},
		} {
			got := lookup.find(tc.text)
			if len(got) != tc.count {
				t.Fatalf("%q: got %d rows, want %d", tc.text, len(got), tc.count)
			}
			if tc.start >= 0 && &got[0] != &source.Messages[tc.start] {
				t.Fatalf("%q did not keep the first exact group", tc.text)
			}
		}
	}
}

func TestReplayPromptWordsMatchStringsFields(t *testing.T) {
	for _, text := range []string{"", " ", "alpha beta", "a\t\nb", "\u2000a\u3000b\u0085", "a\xffb c", "alpha\u200bword"} {
		var got []string
		words := replayPromptWords{text: text}
		for word, ok := words.next(); ok; word, ok = words.next() {
			got = append(got, word)
		}
		if !reflect.DeepEqual(got, strings.Fields(text)) && !(len(got) == 0 && len(strings.Fields(text)) == 0) {
			t.Fatalf("word normalization differs for %q", text)
		}
	}
}

func TestReplayRestorationKeepsPrefixCacheAndClearsDiscardedTail(t *testing.T) {
	h, held, start := replayLookupFixture(4)
	prefix := h.messages[h.replay][messageKey{"turn", "0"}]
	h.replay.Messages = append(h.replay.Messages, ConversationMessage{Role: "agent", TurnID: "turn", ItemID: "removed", Text: "discard"}, ConversationMessage{Role: "you", Text: "discard"})
	h.messages[h.replay][messageKey{"turn", "removed"}] = &messageRow{index: start + 1}
	previous := h.replay.Messages
	h.RestoreDeliveryLocked("fixture", held, start)
	if len(h.replay.Messages) != start+1 || &h.replay.Messages[0] != &previous[0] {
		t.Fatal("restoration copied the prefix or kept the removed suffix")
	}
	if h.messages[h.replay][messageKey{"turn", "0"}] != prefix {
		t.Fatal("restoration discarded the unchanged prefix cache")
	}
	if _, ok := h.messages[h.replay][messageKey{"turn", "removed"}]; ok {
		t.Fatal("discarded row kept a cache entry")
	}
	for _, row := range previous[len(h.replay.Messages):] {
		if !reflect.DeepEqual(row, ConversationMessage{}) {
			t.Fatal("discarded tail retained payload")
		}
	}
	first := h.deliveryLookup
	h.RestoreDeliveryLocked("fixture", held, start)
	if h.deliveryLookup != first {
		t.Fatal("lookup was rebuilt for an unchanged saved baseline")
	}
}

func TestReplayDeliveryLookupResetsWithItsLifecycle(t *testing.T) {
	for _, phase := range []string{"initialize", "resume", "replace", "delete", "finish", "failed-finish"} {
		t.Run(phase, func(t *testing.T) {
			h, held, start := replayLookupFixture(3)
			h.RestoreDeliveryLocked("fixture", held, start)
			if h.deliveryLookup == nil {
				t.Fatal("lookup was not created")
			}
			dir := t.TempDir()
			switch phase {
			case "initialize":
				h.InitializeLocked(dir, "fixture", "codex", dir, true)
			case "resume":
				h.ResumeLocked(dir, "fixture", "codex", dir)
			case "replace":
				h.RestoreSavedLocked(&Transcript{SessionID: "fixture"})
			case "delete":
				h.ReplaceDeletedLocked(&Transcript{SessionID: "fixture", Deleted: true})
			case "finish":
				h.FinishReplayLocked(dir, true)
			case "failed-finish":
				h.FinishReplayLocked(dir, false)
			}
			if h.deliveryLookup != nil {
				t.Fatal("lookup survived its saved replay lifetime")
			}
		})
	}
}

func TestReplayDeliveryLookupRefreshesAfterSavedAppend(t *testing.T) {
	h, held, start := replayLookupFixture(2)
	h.RestoreDeliveryLocked("fixture", held, start)
	previous := h.deliveryLookup
	h.saved.Messages = append(h.saved.Messages, ConversationMessage{Role: deliveredRole, Delivered: &DeliveredMessage{Prompt: "new prompt"}})
	if got := h.replayDeliveredGroup("new prompt"); len(got) != 1 || h.deliveryLookup == previous {
		t.Fatal("lookup missed an appended saved group")
	}
}
