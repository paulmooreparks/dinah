package foundation

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestDisplayPicturesRetainVersionsAndFences(t *testing.T) {
	s, c := newTestStore(t)
	enableTestDisplay(t, s)
	var first MessageKey
	for row := 0; row < 2; row++ {
		meta, _ := json.Marshal(map[string]any{"hostTurn": 1, "nativeTurn": "turn", "nativeItem": "item", "operation": "snapshot-correction"})
		key, _, err := s.StartMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: NewID(), Role: "thought", Metadata: meta})
		if err != nil {
			t.Fatal(err)
		}
		if row == 0 {
			first = key
		}
		for i := 0; i < 34; i++ {
			if _, err = s.AddPicture(t.Context(), key, "image/png", bytes.NewReader([]byte("Invented picture bytes"))); err != nil {
				t.Fatal(err)
			}
		}
		if err = s.CompleteMessage(t.Context(), key); err != nil {
			t.Fatal(err)
		}
	}
	for _, fence := range []int64{1, 2} {
		var source, position int64
		count := 0
		for pages := 0; pages < 4; pages++ {
			pictures, more, err := s.ReadDisplayHistoryPictures(t.Context(), c.ID, first, fence, source, position)
			if err != nil || len(pictures) > 32 {
				t.Fatal(pictures, err)
			}
			for _, p := range pictures {
				if p.ChatID != c.ID || p.Seq > fence {
					t.Fatal("picture escaped source fence", p)
				}
			}
			count += len(pictures)
			if !more {
				break
			}
			last := pictures[len(pictures)-1]
			source, position = last.Seq, last.Position
		}
		if count != 34*int(fence) {
			t.Fatal("version picture references lost", count, fence)
		}
	}
}
