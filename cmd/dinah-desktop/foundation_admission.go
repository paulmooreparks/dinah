package main

import (
	"context"

	"studio/internal/foundation"
)

func (a *App) registerFoundationProviderRun(s *Session, register func() bool) (bool, error) {
	if a.foundation == nil {
		return register(), nil
	}
	session, generation := s.ProviderRunAttachment()
	admitted := false
	err := a.foundation.WithChatAdmission(context.Background(), s.ID(), session, generation, func(foundation.Chat) error {
		// Do not take an attachment lease before entering the store serializer.
		// A deletion or switch may hold it while joining an admitted handler.
		currentSession, currentGeneration := s.ProviderRunAttachment()
		if a.session(s.ID()) != s || currentSession != session || currentGeneration != generation || !s.Open() {
			return foundation.ErrSwitchChanged
		}
		admitted = register()
		return nil
	})
	return admitted, err
}
