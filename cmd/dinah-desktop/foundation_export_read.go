package main

import (
	"context"
	"errors"

	"studio/internal/acp"
	"studio/internal/agents"
	"studio/internal/foundation"
)

// The protocol handler already holds the attachment read lease. This function
// must not acquire it recursively or acquire the store operation serializer.
func (a *App) readFoundationHandoff(ctx context.Context, conn agentConnection, p acp.ReadTextFileParams) (string, bool, error) {
	if a.foundation == nil {
		return "", false, nil
	}
	a.mu.Lock()
	s := a.runtime.ConversationLocked(p.SessionID)
	if s == nil || !s.Open() || a.foundationConnectionLocked(s) != conn {
		a.mu.Unlock()
		return "", true, errors.New("this connection does not own the requested chat")
	}
	chat := s.ID()
	session, generation := s.ProviderRunAttachment()
	a.mu.Unlock()
	f, _, err := a.foundation.OpenActiveHandoff(ctx, chat, session, generation, p.Path)
	if errors.Is(err, foundation.ErrHandoffDenied) || errors.Is(err, foundation.ErrInvalid) {
		return "", false, nil
	}
	if err != nil {
		return "", true, err
	}
	defer f.Close()
	text, err := agents.ReadProviderTextRange(ctx, f, p.Line, p.Limit)
	return text, true, err
}
