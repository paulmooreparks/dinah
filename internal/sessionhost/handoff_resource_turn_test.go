package sessionhost

import (
	"errors"
	"studio/internal/acp"
	"testing"
)

func TestResourceTurnTypedBlocksAndConsumption(t *testing.T) {
	for _, reject := range []bool{false, true} {
		turn, s := turnFixture()
		consumed := false
		turn.host.PendingContinuationContext = func(*Conversation) (string, error) { t.Fatal("legacy string handoff called"); return "", nil }
		turn.host.PendingContinuationBlocks = func(*Conversation) ([]acp.ContentBlock, error) {
			return []acp.ContentBlock{{Type: "text", Text: "brief"}, {Type: "resource_link", URI: "file:///invented/history.md", Name: "history.md", MimeType: "text/markdown"}}, nil
		}
		turn.host.ConsumeContinuationContext = func(*Conversation) { consumed = true }
		turn.host.Call = func(_ Connection, _ string, in any, out any) error {
			params := in.(acp.PromptParams)
			if len(params.Prompt) != 5 || params.Prompt[0].Text != "current task" || params.Prompt[1].Text != "brief" || params.Prompt[2].Type != "resource_link" || params.Prompt[3].Text != "context" {
				t.Fatalf("prompt blocks %+v", params.Prompt)
			}
			if reject {
				return errors.New("invented rejection")
			}
			out.(*acp.PromptResult).StopReason = "end_turn"
			return nil
		}
		p := NewPrompt("current task", []acp.ContentBlock{{Type: "text", Text: "current task"}})
		turn.Run(s, &p)
		if consumed == reject {
			t.Fatal("pending resource consumed on wrong outcome")
		}
	}
}
