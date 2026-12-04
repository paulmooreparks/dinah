package main

import (
	"context"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func (a *App) foundationPrepareReopen(s *Session, conn agentConnection) error {
	if a.foundation == nil {
		return nil
	}
	chat, err := a.foundation.Chat(context.Background(), s.ID())
	if err != nil {
		return err
	}
	return a.foundation.WithChatAdmission(context.Background(), s.ID(), s.ProviderSessionID(), chat.Generation, func(current foundation.Chat) error {
		release := s.WriteNativeAttachment()
		defer release()
		s.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: s.Provider(), NativeID: s.NativeID(), ProviderSessionID: s.ProviderSessionID(), Generation: current.Generation, Connection: conn})
		return nil
	})
}
