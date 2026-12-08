package sessionhost

import (
	"encoding/json"
	"studio/internal/foundation"
	"testing"
)

func TestInterruptedLoadAcceptsOnlyBoundedPlainText(t *testing.T) {
	for _, test := range []struct {
		name, native, update string
		accept               bool
	}{
		{"plain", "native", `{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"original"}}`, true},
		{"wrong session", "other", `{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"original"}}`, false},
		{"compaction", "native", `{"sessionUpdate":"session_compaction"}`, false},
		{"tool", "native", `{"sessionUpdate":"tool_call"}`, false},
		{"snapshot", "native", `{"sessionUpdate":"agent_message_chunk","contentMode":"snapshot","content":{"type":"text","text":"answer"}}`, false},
		{"picture", "native", `{"sessionUpdate":"user_message_chunk","content":{"type":"image","mimeType":"image/png","data":"x"}}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := &Conversation{identity: Identity{NativeID: "native"}, importedReplay: &importedReplayCapture{target: &foundation.ImportedReplay{}}}
			s.captureImportedReplay(test.native, json.RawMessage(test.update))
			if (s.importedReplay != nil) != test.accept {
				t.Fatal("wrong decision")
			}
			if test.accept {
				c := &TranscriptCapture{}
				c.finishImportedReplay(s, false)
				if s.importedReplay != nil {
					t.Fatal("failed native load retained progress")
				}
			}
		})
	}
}

func TestImportedReplayRefusesHiddenHostContextAcrossChunks(t *testing.T) {
	s := &Conversation{identity: Identity{NativeID: "native"}, importedReplay: &importedReplayCapture{target: &foundation.ImportedReplay{}}}
	for _, chunk := range []string{"show ", "[private", " context]"} {
		raw, _ := json.Marshal(map[string]any{"sessionUpdate": "user_message_chunk", "content": map[string]string{"type": "text", "text": chunk}})
		s.captureImportedReplay("native", raw)
	}
	examined := ""
	c := TranscriptCapture{host: TranscriptCaptureHost{VisibleText: func(text string) string { examined = text; return "show " }}}
	c.finishImportedReplay(s, true)
	if examined != "show [private context]" {
		t.Fatalf("wrong source row %q", examined)
	}
}
