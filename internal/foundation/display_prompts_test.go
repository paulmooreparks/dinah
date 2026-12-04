package foundation

import "testing"

func TestDisplayPromptsCrossSegmentsAndHiddenSources(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	if err := s.DeleteChat(t.Context(), chats[0].ID, 1); err != nil {
		t.Fatal(err)
	}
	refs, err := s.ReadHistoryPrompts(t.Context(), chats[2].ID, "", 0, 0, false)
	if err != nil || len(refs) != 3 {
		t.Fatal(refs, err)
	}
	for i, ref := range refs {
		if ref.ChatID != chats[2-i].ID || ref.Segment != 2-i || ref.Seq != 1 {
			t.Fatal("prompt source ordering lost", refs)
		}
	}
	ref := refs[1]
	newer, err := s.ReadHistoryPrompts(t.Context(), chats[2].ID, ref.ChatID, ref.Seq, ref.Fence, true)
	if err != nil || len(newer) != 1 || newer[0].ChatID != chats[2].ID {
		t.Fatal(newer, err)
	}
	older, err := s.ReadHistoryPrompts(t.Context(), chats[2].ID, ref.ChatID, ref.Seq, ref.Fence, false)
	if err != nil || len(older) != 1 || older[0].ChatID != chats[0].ID {
		t.Fatal(older, err)
	}
	if _, err = s.ReadHistoryPrompts(t.Context(), chats[2].ID, ref.ChatID, ref.Seq, ref.Fence+1, false); err == nil {
		t.Fatal("widened prompt cursor accepted")
	}
}
