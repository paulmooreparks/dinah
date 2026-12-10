package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"studio/internal/layout"
	"studio/internal/sessionhost"
)

type nativeSessionRecord struct {
	Provider   string `json:"provider"`
	Prompted   bool   `json:"prompted,omitempty"`
	Succeeded  bool   `json:"succeeded,omitempty"`
	LastFailed bool   `json:"lastFailed,omitempty"`
	Refused    bool   `json:"refused,omitempty"`
}

type missingNativeDetail struct {
	Kind        string `json:"kind"`
	Provider    string `json:"provider"`
	SessionID   string `json:"sessionId"`
	Recoverable bool   `json:"recoverable"`
}

type missingNativeError struct{ detail missingNativeDetail }

func (e *missingNativeError) Error() string {
	if e.detail.Kind == "session-unverified" {
		return "The first turn did not finish; continue from saved history to reopen this chat."
	}
	if e.detail.Kind == "handoff-pending" {
		return "This chat's first message has not been sent yet, so it is continued from its saved history in a new session."
	}
	return "The provider could not reopen this session. Continue from saved history instead of retrying this native ID."
}
func (e *missingNativeError) ErrorDetail() any { return e.detail }

func (a *App) missingNative(id, provider string) error {
	return &missingNativeError{missingNativeDetail{Kind: "session-not-found", Provider: provider, SessionID: id, Recoverable: a.SavedConversation(id).Recoverable}}
}

func (a *App) unverifiedNative(id, provider string) error {
	return &missingNativeError{missingNativeDetail{Kind: "session-unverified", Provider: provider, SessionID: id, Recoverable: a.SavedConversation(id).Recoverable}}
}

func (a *App) nativeRecoveryKey(id string) string {
	if a.foundation != nil {
		return id
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if recipient := a.chatRecipientLocked(id); recipient != "" {
		return recipient
	}
	if recipient := a.settings.RemovedChats[id].Recipient; recipient != "" {
		return recipient
	}
	return id
}

func (a *App) beforeNativePrompt(s *Session) error {
	return a.beginNativePrompt(context.Background(), s)
}
func (a *App) afterNativePrompt(s *Session, promptErr error) error {
	return a.finishNativePrompt(s, promptErr)
}

func (a *App) beforeNativeOpen(ws, id string, override map[string]json.RawMessage) (SessionInfo, bool, error) {
	if a.removedChat(id) {
		return SessionInfo{}, true, errors.New("this chat was removed")
	}
	if a.foundation != nil {
		return a.beforeFoundationOpen(ws, id, override)
	}
	if s := a.session(id); s != nil && s.Info().Open {
		return SessionInfo{}, false, nil
	}
	// A chat moved here from another computer is never loaded by its
	// provider; its next message continues it (moved_chats.go).
	if err := a.openMoved(id); err != nil {
		return SessionInfo{}, true, err
	}
	provider, err := a.savedSessionProvider(id)
	if err != nil {
		return SessionInfo{}, true, err
	}
	r, recordErr := a.nativeRecord(id)
	if recordErr != nil {
		return SessionInfo{}, true, recordErr
	}
	if r.Provider == provider && r.Prompted && r.LastFailed && !r.Succeeded {
		return SessionInfo{}, true, a.unverifiedNative(id, provider)
	}
	if r.Refused && r.Provider == provider {
		return SessionInfo{}, true, a.missingNative(id, provider)
	}
	if !r.Prompted {
		head, readErr := sessionhost.ReadTranscriptHead(configDir(), id)
		if readErr == nil && head.PendingHandoff && head.ParentSessionID != "" {
			// Recovery still requires the complete persisted history. Ordinary
			// native opens need only the small pending-handoff header above.
			tr, readErr := a.readTranscript(id)
			if readErr == nil && len(tr.Messages) == 0 && tr.Handoff != "" {
				info, err := a.recoverNativeSession(ws, id, provider)
				return info, true, err
			}
		}
	}
	return SessionInfo{}, false, nil
}

func (a *App) nativeSessionMissing(ws, id string, override map[string]json.RawMessage, refused error) (SessionInfo, error) {
	if a.foundation != nil {
		chat, err := a.foundationSwitchChat(id)
		if err != nil {
			return SessionInfo{}, err
		}
		return a.foundationContinueMissingNative(id, chat.Provider, override)
	}
	provider, err := a.savedSessionProvider(id)
	if err != nil {
		return SessionInfo{}, err
	}
	if err := a.changeNativeRecord(id, false, func(r *nativeSessionRecord) { r.Provider, r.Refused = provider, true }); err != nil {
		return SessionInfo{}, errors.Join(refused, err)
	}
	record, recordErr := a.nativeRecord(id)
	if recordErr != nil {
		return SessionInfo{}, errors.Join(refused, recordErr)
	}
	if record.LastFailed || !a.SavedConversation(id).Recoverable {
		return SessionInfo{}, a.missingNative(id, provider)
	}
	return a.recoverNativeSession(ws, id, provider)
}

func (a *App) recoverNativeSession(ws, id, provider string) (SessionInfo, error) {
	key := a.nativeRecoveryKey(id)
	refusal := a.missingNative(id, provider)
	r, recordErr := a.nativeRecord(id)
	if recordErr != nil {
		return SessionInfo{}, recordErr
	}
	if !r.Refused && r.Prompted {
		refusal = a.unverifiedNative(id, provider)
	} else if !r.Refused {
		// Never prompted: nothing failed, the handoff is still to be delivered.
		refusal = &missingNativeError{missingNativeDetail{Kind: "handoff-pending", Provider: provider, SessionID: id, Recoverable: a.SavedConversation(id).Recoverable}}
	}
	// A wake attempt must finish with its exact original target before a
	// recipient-preserving recovery can publish the replacement target.
	if _, _, active := a.busCoordinator().CurrentDeliveryAttempt(id); active {
		return SessionInfo{}, refusal
	}
	if _, err := a.reserveNativeAttempt(key, id, refusal); err != nil {
		return SessionInfo{}, err
	}
	model := a.nativeRecoveryModel(id, provider)
	preview, err := a.PreviewSessionRecoveryModel(id, provider, model)
	if err != nil {
		return SessionInfo{}, errors.Join(refusal, fmt.Errorf("saved-history recovery could not be prepared: %w", err))
	}
	if !layout.SamePath(preview.Facts.From.Workspace, ws) {
		return SessionInfo{}, errors.New("the saved conversation belongs to another workspace")
	}
	result, err := a.RecoverSessionModel(id, provider, preview.Revision, model)
	if err != nil {
		return SessionInfo{}, errors.Join(a.missingNative(id, provider), err)
	}
	s := a.session(result.Session.ID)
	if s == nil {
		return SessionInfo{}, errors.Join(refusal, errors.New("the recovered session disconnected before it could open"))
	}
	info := s.InfoVersioned()
	info.Notes = append(info.Notes, "The previous native session could not be resumed; this chat continues from its saved history.")
	return info, nil
}

func (a *App) nativeRecoveryModel(id, provider string) string {
	if a.foundation != nil {
		c, err := a.foundation.Chat(context.Background(), id)
		if err != nil {
			return ""
		}
		p, err := a.foundation.Session(context.Background(), c.ActiveSessionID)
		if err != nil {
			return ""
		}
		return p.Model
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	catalog := a.settings.ProviderCatalogs[provider]
	if len(catalog) == 0 {
		catalog = a.settings.Catalog
	}
	for _, option := range catalog {
		if option.Category == "model" {
			var model string
			if json.Unmarshal(a.chatOptionsLocked(id)[option.ID], &model) == nil {
				return model
			}
		}
	}
	return ""
}
