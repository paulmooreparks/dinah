package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"studio/internal/appletcontext"
	"studio/internal/bus"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

const continuationContextHeading = sessionhost.ContinuationContextHeading

type ConversationMessage = sessionhost.ConversationMessage

type conversationTranscript = sessionhost.Transcript

type SessionContinuationView = sessionhost.SessionContinuationView

type SessionContinuationPreview = sessionhost.SessionContinuationPreview

type SessionContinuationResult = sessionhost.SessionContinuationResult

func transcriptPath(id string) string { return sessionhost.TranscriptPath(configDir(), id) }

// readTranscriptFile reads a chat's saved copy from the conversations folder,
// where chats were kept before the chat store.
func readTranscriptFile(id string) (*conversationTranscript, error) {
	return sessionhost.ReadTranscript(configDir(), id)
}

// readTranscript is a chat's conversation as its saved copy gives it. With the
// chat store it is read from the store, across the chat's history segments,
// since the conversations folder is not written once chats are in the store:
// from 3 December 2026 every caller of the file read had quietly lost its
// input, and judgements such as reply suggestions and titles stopped.
func (a *App) readTranscript(id string) (*conversationTranscript, error) {
	if a.foundation == nil {
		return readTranscriptFile(id)
	}
	return a.foundationTranscript(context.Background(), id)
}

// storedChat is a chat in the chat store with its active provider session,
// which holds its program and model; the chat's own record holds neither.
func (a *App) storedChat(ctx context.Context, id string) (foundation.Chat, foundation.ProviderSession, error) {
	chat, err := a.foundation.Chat(ctx, id)
	if err != nil {
		return chat, foundation.ProviderSession{}, err
	}
	session, err := a.foundation.Session(ctx, chat.ActiveSessionID)
	return chat, session, err
}

// foundationTranscript builds a chat's transcript from the chat store: its
// program, workspace and each message's role, text and completeness, in
// order, including the history of the records it continues.
func (a *App) foundationTranscript(ctx context.Context, id string) (*conversationTranscript, error) {
	chat, session, err := a.storedChat(ctx, id)
	if err != nil {
		return nil, err
	}
	tr := &conversationTranscript{SessionID: chat.ID, Provider: session.Provider, Workspace: chat.Workspace, Complete: true}
	err = a.foundation.StreamHistory(ctx, chat.ID, 0, func(_ foundation.HistorySegment, r *foundation.HistoryMessageReader) error {
		var text strings.Builder
		if err := r.WriteText("text", &text); err != nil {
			return err
		}
		m := sessionhost.ConversationMessage{Role: r.Message.Role, Text: text.String(), Provider: r.Provider.Provider, MessageComplete: r.Message.Complete}
		if len(r.Message.Metadata) > 0 {
			var meta struct {
				Delivered *sessionhost.DeliveredMessage `json:"delivered"`
			}
			if json.Unmarshal(r.Message.Metadata, &meta) == nil {
				m.Delivered = meta.Delivered
			}
		}
		tr.Messages = append(tr.Messages, m)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return tr, nil
}
func writeTranscript(tr *conversationTranscript) error {
	if folderClosed() {
		return errFolderClosed
	}
	return sessionhost.WriteTranscript(configDir(), tr)
}

// errOutsideHistory is what saved copies said when the agent's replay held
// messages they lacked, before such a replay became the saved copy. Saved
// copies keep this text and it is compared with them, so it keeps Dinah's
// name whatever the product is.
const errOutsideHistory = sessionhost.OutsideHistory

// errInterruptedTurn is what a saved copy says when its last turn never
// finished being captured, most often because Dinah closed during it. The
// copy holds everything up to that point, so the chat can still be
// recovered or continued, with a note that the turn's end may be missing
// (Paul, 26 October 2026).
const errInterruptedTurn = sessionhost.InterruptedTurn

// interruptedTurn reports whether a saved copy's only flaw is a last turn
// that was cut off. A turn in progress also leaves the copy marked
// incomplete, so callers check that no turn is running first.
func interruptedTurn(tr *conversationTranscript) bool {
	return sessionhost.InterruptedHistory(tr)
}

// interruptedTurnNote is the line a handoff carries after a cut-off turn.
var interruptedTurnNote = "The last turn of this chat was cut off before it finished, when " + product.Name + " closed or the agent stopped, so anything the agent did after the last message above is missing from this history."

func replayRepresented(saved, replayed []ConversationMessage) bool {
	return sessionhost.ReplayRepresented(saved, replayed)
}

// newVisibleConversationText retains enough raw overlap for every bounded
// context and hook marker recognized by visibleConversationText.
func newVisibleConversationText() *sessionhost.VisibleTextStream {
	return &sessionhost.VisibleTextStream{
		Filter:            visibleConversationText,
		Overlap:           appletcontext.MaxTokenBytes,
		Prefixes:          []string{appletcontext.Prefix, "[Dinah chat: ", "[Dinah turn: ", appletContextHeading, continuationContextHeading, standingHeading},
		Stops:             []string{appletContextHeading, continuationContextHeading, standingHeading},
		CompositePrefixes: []string{"[Dinah chat: ", "[Dinah turn: "},
	}
}

func visibleConversationText(text string) string {
	for _, marker := range []string{appletContextHeading, continuationContextHeading, standingHeading} {
		if at := strings.Index(text, marker); at >= 0 {
			text = text[:at]
		}
	}
	// The marker for the hooks follows the applet context, but an agent may
	// replay it as a part of its own (steers.go).
	return redactAppletContexts(bus.StripMarkers(text))
}

func transcriptHistory(id, workspace string, seen map[string]bool) ([]ConversationMessage, error) {
	return sessionhost.TranscriptHistory(configDir, id, workspace, seen)
}

// continuationContext is the handoff text for a history, built to the
// budget of the provider it goes to (continuation_budget.go). It returns the
// text and how many earlier messages it summarised.
func continuationContext(history []ConversationMessage, budget int) (string, int) {
	return compactHandoff(history, budget)
}

func (a *App) PreviewSessionContinuation(id, provider string) (SessionContinuationPreview, error) {
	if a.foundation != nil {
		return a.foundationSwitchPreview(id, provider)
	}
	p, err := a.continuations().PreviewSession(id, provider)
	if warning := a.transferWarning(id); warning != "" {
		p.Warnings = append(p.Warnings, warning)
	}
	return p, err
}

func (a *App) ContinueSessionWithProvider(id, provider, revision string) (SessionContinuationResult, error) {
	if a.foundation != nil {
		return a.foundationContinue(id, provider, revision, nil, nil)
	}
	return a.continuations().ContinueSession(id, provider, revision)
}

// PreviewSessionWorkspaceMove is what continuing the chat in another workspace would
// hand the new chat, with the facts the confirmation shows. workspace is the
// workspace's folder, as NewSessionAt takes it.
func (a *App) PreviewSessionWorkspaceMove(id, workspace string) (SessionContinuationPreview, error) {
	return a.continuations().PreviewWorkspace(id, workspace)
}

// ContinueSessionInWorkspace moves a chat to another workspace by continuing it
// there with the same provider. The old chat stays where it was, linked to the new
// one, and when the move fails it is as it was.
func (a *App) ContinueSessionInWorkspace(id, workspace, revision string) (SessionContinuationResult, error) {
	if a.foundation != nil {
		return SessionContinuationResult{}, errors.New("continuation is unavailable for fresh chats")
	}
	return a.continuations().ContinueInWorkspace(id, workspace, revision)
}

// DismissSwitchFailure clears the failure a chat's switch left in its information.
func (a *App) DismissSwitchFailure(id string) error {
	s := a.session(id)
	if s == nil {
		return errors.New("that chat is not open")
	}
	s.DismissSwitchFailure()
	sessionhost.EmitSession(a.emit, s)
	return nil
}

func (a *App) SessionContinuation(id string) (SessionContinuationView, error) {
	if a.foundation != nil {
		return SessionContinuationView{}, nil
	}
	return a.continuations().View(id)
}

// SavedConversationView is a chat as Dinah saved it, for showing
// when its window is restored without asking the agent to replay it.
// Available is false when
// there is no complete saved copy to show, and the agent's replay is then
// the only history.
type SavedConversationView = sessionhost.SavedConversationView

// SavedConversation is the saved copy of a chat.
func (a *App) SavedConversation(id string) SavedConversationView {
	if a.foundation != nil {
		return SavedConversationView{}
	}
	return a.continuations().Saved(id)
}

func conversationChild(id string) string {
	links, _ := conversationLinks()
	return links[id]
}

type transcriptHead = sessionhost.TranscriptHead

func conversationLinks() (map[string]string, map[string]*transcriptHead) {
	return sessionhost.ConversationLinks(configDir())
}

// savedSummary is the nearest summary kept beside a chat or its ancestors:
// everything before that chat, one line a message. It stands in for the
// earlier history when that history cannot be read.
func savedSummary(id string) string {
	return sessionhost.SavedSummary(configDir, id)
}

func conversationAppletInvocations(workspace, id string) ([]AppletInvocation, error) {
	saved, err := appletStore().Saved(workspace)
	if err != nil {
		return nil, err
	}
	var out []AppletInvocation
	for _, v := range saved {
		if v.OwnerKind == "chat" && v.OwnerID == id {
			out = append(out, v)
		}
	}
	return out, nil
}

func (a *App) ResolveSessionContinuation(id string) (string, error) {
	if a.foundation != nil {
		_, err := a.foundation.Chat(context.Background(), id)
		return id, err
	}
	if a.removedChat(id) {
		return "", errors.New("this chat was removed")
	}
	return a.continuations().Resolve(id)
}
