package sessionhost

import (
	"reflect"
	"testing"

	"studio/internal/acp"
)

func TestReplayedPromptPictureOccurrences(t *testing.T) {
	a := acp.ContentBlock{Type: "image", MimeType: "image/png", Data: "YQ=="}
	b := acp.ContentBlock{Type: "image", MimeType: "image/png", Data: "Yg=="}
	c := acp.ContentBlock{Type: "image", MimeType: "image/png", Data: "Yw=="}
	for _, replace := range []bool{false, true} {
		h := History{
			saved:  &Transcript{Messages: []ConversationMessage{{Role: "you", Text: "pic", Images: []acp.ContentBlock{a, b, a}}}},
			replay: &Transcript{Messages: []ConversationMessage{{Role: "you", Text: "pic", Images: []acp.ContentBlock{a, c, c}}}},
		}
		h.reconcilePromptPictures(replace)
		got := h.saved.Messages
		if replace {
			got = h.replay.Messages
		}
		if !reflect.DeepEqual(got[0].Images, []acp.ContentBlock{a, b, a, c, c}) {
			t.Fatal("occurrence order changed", got)
		}
	}
}

func TestReplayKeepsUnidentifiedPicturesOnTheirOriginalPrompts(t *testing.T) {
	first := ConversationMessage{Role: "you", Text: "same", Images: []acp.ContentBlock{{Type: "image", Data: "YQ=="}}}
	last := ConversationMessage{Role: "you", Text: "same", Images: []acp.ContentBlock{{Type: "image", Data: "Yg=="}}}
	plain := ConversationMessage{Role: "you", Text: "same"}
	answer := ConversationMessage{Role: "agent", Text: "answer"}
	h := History{saved: &Transcript{Messages: []ConversationMessage{first, answer, last}}, replay: &Transcript{Messages: []ConversationMessage{plain, answer}}}
	h.reconcilePromptPictures(true)
	if !reflect.DeepEqual(h.replay.Messages, []ConversationMessage{first, last, plain, answer}) {
		t.Fatalf("ambiguous replay claimed another prompt's pictures: %+v", h.replay.Messages)
	}
}
