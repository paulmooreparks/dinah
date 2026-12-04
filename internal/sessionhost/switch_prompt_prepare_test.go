package sessionhost

import (
	"context"
	"errors"
	"testing"

	"studio/internal/acp"
)

func TestSwitchPromptPreparationFailureCannotQueueRetry(t *testing.T) {
	runner, chat := turnFixture()
	chat.foundationCapture = &FoundationCapture{}
	chat.foundationGeneration = 2
	chat.ReleaseWork()
	chat.SetSwitching(true)
	runner.host.RebindPrompt = func(*Conversation, Prompt) (Prompt, error) {
		return Prompt{}, errors.New("invented preparation refusal")
	}
	called, err := runner.RunSwitchPrompt(context.Background(), chat, 2, NewPrompt("handoff", nil), func(context.Context, Connection, acp.PromptParams, any) error {
		t.Fatal("refused handoff reached transport")
		return nil
	})
	if called || err == nil {
		t.Fatal("preparation refusal was accepted")
	}
	chat.SetSwitching(false)
	if chat.TakeWaiting() != nil || chat.Working() {
		t.Fatal("owned handoff was queued for an automatic retry")
	}
}
