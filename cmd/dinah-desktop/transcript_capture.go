package main

import "studio/internal/sessionhost"

func (a *App) transcriptCapture() *sessionhost.TranscriptCapture {
	a.captureOnce.Do(func() {
		a.captureService = sessionhost.NewTranscriptCapture(&a.cmu, sessionhost.TranscriptCaptureHost{
			Foundation:     a.foundationCapture(),
			StateDir:       configDir,
			Session:        a.session,
			FlushReplay:    a.flushReplay,
			ReplayBatch:    replayBatch,
			VisibleText:    visibleConversationText,
			NewVisibleText: newVisibleConversationText,
			RedactText:     redactAppletContexts,
			Log:            logf,
			Emit:           a.emit,
			TurnEnd:        func(id, reason string, err error) { a.chatLogs().TurnEnd(id, reason, err) },
		})
	})
	return a.captureService
}

func (a *App) foundationCapture() *sessionhost.FoundationCapture {
	if a.foundation == nil {
		return nil
	}
	return &sessionhost.FoundationCapture{Store: a.foundation, Emit: a.emit}
}
