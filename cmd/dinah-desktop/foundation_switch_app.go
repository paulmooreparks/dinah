package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"studio/internal/acp"
	"studio/internal/agents"
	"studio/internal/foundation"
	"studio/internal/layout"
	"studio/internal/providers"
	"studio/internal/sessionhost"
)

func (a *App) foundationSwitchChat(id string) (foundation.Chat, error) {
	chat, err := a.foundation.Chat(context.Background(), id)
	if err != nil {
		return chat, err
	}
	saved, err := a.foundation.Session(context.Background(), chat.ActiveSessionID)
	if err == nil {
		chat.Provider, chat.Model = saved.Provider, saved.Model
	}
	return chat, err
}

func (a *App) foundationSwitchOptions(chat foundation.Chat, provider string) map[string]json.RawMessage {
	values, _ := a.foundationSwitchOptionsFrom(chat, provider)
	return values
}

// foundationSwitchOptionsFrom also says whether the options are the chat's own
// saved ones, as against the provider's present new-chat defaults, which are what a
// chat with no saved options is given.
func (a *App) foundationSwitchOptionsFrom(chat foundation.Chat, provider string) (map[string]json.RawMessage, bool) {
	if s := a.session(chat.ID); (s == nil || !s.Open()) && chat.Provider == provider {
		if saved, err := a.foundation.Session(context.Background(), chat.ActiveSessionID); err == nil {
			var values map[string]json.RawMessage
			if json.Unmarshal(saved.Options, &values) == nil && values != nil {
				return values, true
			}
		}
	}
	return a.newChatDefaults(provider), false
}

func (a *App) foundationSwitchPreview(id, provider string) (SessionContinuationPreview, error) {
	var out SessionContinuationPreview
	provider = normalizedProvider(provider)
	if !supportedPreferenceProvider(provider) {
		return out, errors.New("choose an available provider")
	}
	chat, err := a.foundationSwitchChat(id)
	if err != nil {
		return out, err
	}
	chosen := a.foundationSwitchOptions(chat, provider)
	stamp, err := json.Marshal(struct {
		Chat     foundation.Chat
		Provider string
		Options  map[string]json.RawMessage
	}{chat, provider, chosen})
	if err != nil {
		return out, err
	}
	out.SourceSessionID, out.Provider = id, provider
	out.Revision = fmt.Sprintf("%x", sha256.Sum256(stamp))
	out.Facts.Kind = sessionhost.SwitchProvider
	out.Facts.From = sessionhost.SwitchEnd{Provider: chat.Provider, ProviderName: providerName(chat.Provider), Model: chat.Model, Workspace: chat.Workspace}
	out.Facts.To = sessionhost.SwitchEnd{Provider: provider, ProviderName: providerName(provider), Workspace: chat.Workspace}
	if raw := chosen["model"]; raw != nil {
		_ = json.Unmarshal(raw, &out.Facts.To.Model)
	}
	if s := a.session(id); s != nil {
		out.Facts.Running.Turn = s.Working()
		out.Facts.Running.CanStop = s.Working()
		if s.Switching() {
			out.Blocked = "This chat is already changing provider."
		}
		if s.Working() {
			out.Blocked = "Stop the current turn before continuing."
		}
		for _, option := range s.Options() {
			value := string(option.CurrentValue)
			var text string
			if json.Unmarshal(option.CurrentValue, &text) == nil {
				value = text
				if label := agents.ValueName(option.Options, text); label != "" {
					value = label
				}
			}
			out.Facts.NotCarried = append(out.Facts.NotCarried, sessionhost.OptionFact{ID: option.ID, Name: option.Name, Value: value})
		}
	}
	return out, nil
}

// foundationContinue switches the chat to provider. reopen is nil for a switch the
// person chose, which refuses when the destination cannot confirm a setting. It is
// the provider's reopening context when the chat is being opened again on a new
// provider session because its own is missing: then a setting other than the model
// that the new session does not offer, or does not answer for in time, is left at
// the provider's value and said in the chat, as the ordinary reopening does, and a
// model that is not offered uses its equivalent or the person's stored substitute or
// stops with the refusal that offers the choice. override is a value the person
// chose for an option in place of the saved one.
func (a *App) foundationContinue(id, provider, revision string, override map[string]json.RawMessage, reopen *sessionhost.Reopening) (SessionContinuationResult, error) {
	preview, err := a.foundationSwitchPreview(id, provider)
	if err != nil {
		return SessionContinuationResult{}, err
	}
	if revision != preview.Revision {
		return SessionContinuationResult{}, errors.New("the chat or destination settings changed; review the switch again")
	}
	if preview.Blocked != "" {
		return SessionContinuationResult{}, errors.New(preview.Blocked)
	}
	chat, err := a.foundationSwitchChat(id)
	if err != nil {
		return SessionContinuationResult{}, err
	}
	chosen, own := a.foundationSwitchOptionsFrom(chat, preview.Provider)
	if len(override) > 0 {
		merged := copyPreferenceValues(chosen)
		if merged == nil {
			merged = map[string]json.RawMessage{}
		}
		for option, value := range override {
			merged[option] = append(json.RawMessage(nil), value...)
		}
		chosen = merged
	}
	options, err := json.Marshal(chosen)
	if err != nil {
		return SessionContinuationResult{}, err
	}
	// Recheck the preview after taking the configuration snapshot used to allocate.
	again, err := a.foundationSwitchPreview(id, provider)
	if err != nil || again.Revision != revision {
		return SessionContinuationResult{}, errors.New("the chat or destination settings changed; review the switch again")
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	var notes []string
	host, release := a.foundationSwitchHost(ctx, id, chosen, reopen, own, &notes)
	defer release()
	_, err = a.foundation.Switch(ctx, foundation.SwitchRequest{ChatID: id, Provider: preview.Provider, ExpectedGeneration: chat.Generation, Options: options}, host)
	if err != nil {
		return SessionContinuationResult{}, err
	}
	s := a.session(id)
	if s == nil {
		return SessionContinuationResult{}, errors.New("the activated chat is unavailable")
	}
	info := s.InfoVersioned()
	info.Notes = append(info.Notes, notes...)
	return SessionContinuationResult{Session: info}, nil
}

func (a *App) beforeFoundationOpen(ws, id string, override map[string]json.RawMessage) (SessionInfo, bool, error) {
	chat, err := a.foundationSwitchChat(id)
	if err != nil {
		return SessionInfo{}, true, err
	}
	if !layout.SamePath(ws, chat.Workspace) {
		return SessionInfo{}, true, errors.New("the chat belongs to another workspace")
	}
	if s := a.session(id); s != nil && s.Open() {
		return s.InfoVersioned(), true, nil
	}
	status, err := a.foundation.SwitchOutcome(context.Background(), id)
	if err != nil {
		return SessionInfo{}, true, err
	}
	if status != foundation.SwitchSendAccepted {
		return SessionInfo{}, true, errors.New("the previous handoff was rejected or its outcome is unknown; explicitly continue from saved history before sending again")
	}
	saved, err := a.foundation.Session(context.Background(), chat.ActiveSessionID)
	if err != nil {
		return SessionInfo{}, true, err
	}
	if saved.NativeID == "" {
		info, err := a.foundationContinueMissingNative(id, chat.Provider, override)
		return info, true, err
	}
	// The ordinary lifecycle reconnects the stored native ID without a turn.
	return SessionInfo{}, false, nil
}

// foundationContinueMissingNative opens a chat again on a new provider session
// when its own is missing. It is the ordinary reopening of a chat, so it passes the
// provider's reopening context and the person's override, where a switch the person
// chose passes neither.
func (a *App) foundationContinueMissingNative(id, provider string, override map[string]json.RawMessage) (SessionInfo, error) {
	preview, err := a.foundationSwitchPreview(id, provider)
	if err != nil {
		return SessionInfo{}, err
	}
	result, err := a.foundationContinue(id, provider, preview.Revision, override, a.reopeningFor(provider))
	return result.Session, err
}

// All target authority belongs to this operation until activation. No new
// logical chat, bus membership, history copy or durable intent is created here.
// reopen is nil for a switch the person chose: a setting the destination does not
// confirm refuses it. With a reopening context the settings are restored as a chat
// reopened on its stored session has them restored. ownOptions says the chosen
// options are the chat's own saved ones. notes receives the lines to show in the
// chat for what was left at the provider's value.
func (a *App) foundationSwitchHost(ctx context.Context, id string, chosen map[string]json.RawMessage, reopen *sessionhost.Reopening, ownOptions bool, notes *[]string) (foundation.SwitchHost, func()) {
	var appliedSubs []sessionhost.AppliedSubstitution
	var live *Session
	var conn agentConnection
	var channel *appletChannel
	var binding *preparedAppletBinding
	var unlockAttachment func()
	var targetOptions []acp.ConfigOption
	var canClose bool
	var activated bool
	var gateOwned bool
	resumeWaiting := true
	var released sync.Once
	release := func() {
		released.Do(func() {
			if binding != nil {
				binding.release()
			}
			if unlockAttachment != nil {
				unlockAttachment()
				unlockAttachment = nil
			}
			if channel != nil && !activated {
				a.revokeAppletChannel(channel)
			}
			if live != nil && gateOwned {
				live.SetSwitching(false)
				if resumeWaiting {
					a.turnIO().StartWaiting(live)
				}
			}
		})
	}
	host := foundation.SwitchHost{WriteExport: a.writeFoundationHandoff}
	host.EndTurn = func(drainCtx context.Context, source foundation.Chat, cancel bool) (func(), error) {
		live = a.session(id)
		if live == nil || !live.Open() {
			identity, err := a.foundationSavedIdentity(sessionhost.Identity{ID: id})
			if err != nil {
				return nil, err
			}
			live = sessionhost.NewConversation(identity, sessionhost.InitialActivity{Open: true}, false, false)
		} else {
			attachment, generation := live.ProviderRunAttachment()
			if attachment != source.ActiveSessionID || generation != source.Generation {
				return nil, foundation.ErrSwitchChanged
			}
			if live.Switching() {
				return nil, errors.New("the chat is already changing provider")
			}
		}
		a.mu.Lock()
		live.SetSwitching(true)
		a.mu.Unlock()
		a.cancelChatHandoffReads(live.Cwd(), id)
		gateOwned = true
		if cancel {
			if err := a.turnIO().CancelConversation(live); err != nil {
				return release, err
			}
		}
		wait, stop := context.WithTimeout(drainCtx, 5*time.Second)
		defer stop()
		if err := live.WaitProviderRuns(wait); err != nil {
			return release, err
		}
		unlockAttachment = live.WriteNativeAttachment()
		return release, nil
	}
	discardNative := func(native string) {
		// A provider close may issue callbacks. The prepared bridge pin belongs
		// only around activation and must end before any further native RPC.
		if binding != nil {
			binding.release()
		}
		if native != "" && canClose {
			closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := conn.Call(closeCtx, "session/close", acp.CloseSessionParams{SessionID: native}, nil); err != nil {
				logf("chat", "warning", "could not close an unactivated provider session: %v", err)
			}
		}
	}
	host.Discard = func(target foundation.ProviderSession) { discardNative(target.NativeID) }
	host.Allocate = func(allocateCtx context.Context, target foundation.SwitchTarget) (prepared foundation.ProviderSession, err error) {
		if err := a.prepareProviderApplets(target.Provider, target.Chat.Workspace); err != nil {
			return foundation.ProviderSession{}, err
		}
		var init acp.InitializeResult
		conn, init, err = a.lifecycle().Live(target.Provider)
		if err != nil {
			return foundation.ProviderSession{}, err
		}
		canClose = init.AgentCapabilities.SessionCapabilities.Close != nil
		if _, ok := conn.(sessionhost.PromptDispatcher); !ok {
			return foundation.ProviderSession{}, errors.New("the provider cannot report prompt dispatch")
		}
		var servers []any
		channel, servers, err = a.newAppletChannel(conn, target.Chat.Workspace)
		if err != nil {
			return foundation.ProviderSession{}, err
		}
		if providers.For(target.Provider).ManagedServers {
			servers, err = a.managedAppletServers()
		}
		if err == nil {
			servers, err = a.withDiagramServers(channel, target.Provider, target.Chat.Workspace, servers)
		}
		if err == nil {
			servers, err = a.adoptBusServer(&lifecycleChannel{app: a, channel: channel}, a.busSessionID(id), target.Chat.Workspace, servers)
		}
		if err != nil {
			return foundation.ProviderSession{}, err
		}
		var ns acp.NewSessionResult
		err = callNativeAllocation(allocateCtx, conn, allocationRequest{params: a.configuredProviderSessionParams(target.Provider, target.Chat.Workspace, a.busSessionID(id), servers, chosen), received: func(native string) error {
			if native == "" {
				return errors.New("provider returned an empty native session")
			}
			return nil
		}}, &ns)
		if err != nil {
			return foundation.ProviderSession{}, err
		}
		defer func() {
			if err != nil {
				discardNative(ns.SessionID)
			}
		}()
		settings := sessionhost.NewOptions(sessionhost.OptionsHost{Call: func(c sessionhost.Connection, method string, params, out any) error {
			return c.Call(allocateCtx, method, params, out)
		}})
		settings.RestoreLimit = a.optionService().RestoreLimit
		var applied []sessionhost.AppliedSubstitution
		targetOptions, applied, err = settings.Restore(conn, ns.SessionID, ns.ConfigOptions, chosen, reopen)
		if err != nil {
			return foundation.ProviderSession{}, err
		}
		if len(applied) != 0 && reopen == nil {
			return foundation.ProviderSession{}, errors.New("the target did not confirm its configured settings")
		}
		appliedSubs = applied
		select {
		case <-conn.Done():
			return foundation.ProviderSession{}, errors.New("the target provider stopped")
		default:
		}
		binding, err = a.prepareAppletBinding(channel, id)
		if err != nil {
			return foundation.ProviderSession{}, err
		}
		var model string
		if option, ok := agents.ModelOption(targetOptions); ok {
			_ = json.Unmarshal(option.CurrentValue, &model)
		}
		effective := copyPreferenceValues(chosen)
		if effective == nil {
			effective = map[string]json.RawMessage{}
		}
		for _, option := range targetOptions {
			if len(option.CurrentValue) != 0 {
				effective[option.ID] = append(json.RawMessage(nil), option.CurrentValue...)
			}
		}
		// A setting left at the provider's value keeps the chat's saved choice, which is
		// asked for again the next time the chat is opened. A default nobody chose for
		// this chat is not kept as if it were its own.
		for _, sub := range appliedSubs {
			switch {
			case !ownOptions:
				delete(effective, sub.Option)
			case len(sub.From) != 0:
				effective[sub.Option] = append(json.RawMessage(nil), sub.From...)
			}
		}
		values, err := json.Marshal(effective)
		return foundation.ProviderSession{ID: foundation.NewID(), ChatID: id, Provider: target.Provider, NativeID: ns.SessionID, Model: model, Options: values}, err
	}
	host.Activated = func(current foundation.SwitchAttachment) {
		live.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: current.Session.Provider, NativeID: current.Session.NativeID, ProviderSessionID: current.Session.ID, Generation: current.Chat.Generation, Connection: conn})
		live.UpdateOptions(targetOptions)
		overrides := map[string]sessionhost.OptionOverride{}
		for _, sub := range appliedSubs {
			if ownOptions {
				overrides[sub.Option] = sessionhost.OptionOverride{From: sub.From, To: sub.To}
				if note := sub.Note(); note != "" {
					a.chatLogs().Note(id, note)
					if notes != nil {
						*notes = append(*notes, note)
					}
				}
			}
			if sub.Unanswered() {
				logf("chat", "warning", "chat %s was opened with settings unrestored: %s", id, sub.Note())
			}
		}
		if len(overrides) == 0 {
			overrides = nil
		}
		live.SetOverrides(overrides)
		live.SetRestoring(false)
		a.mu.Lock()
		a.runtime.PutConversationLocked(id, live)
		a.mu.Unlock()
		a.busCoordinator().JoinBus(live, a.busSessionID(id))
		a.transcriptCapture().Initialize(live, false)
		binding.activate()
		activated = true
		resumeWaiting = false
		if unlockAttachment != nil {
			unlockAttachment()
			unlockAttachment = nil
		}
		sessionhost.EmitSession(a.emit, live)
		sessionhost.EmitOptions(a.emit, live, nil)
	}
	host.Send = func(sendCtx context.Context, delivery foundation.SwitchDelivery) (foundation.SwitchSendStatus, error) {
		p := sessionhost.NewPrompt(delivery.Brief, []acp.ContentBlock{{Type: "text", Text: delivery.Brief}, delivery.Resource}).WithLabel("handoff")
		type outcome struct {
			status foundation.SwitchSendStatus
			err    error
		}
		done := make(chan outcome, 1)
		if !a.turnIO().StartWork(func() {
			called, err := a.turnIO().RunSwitchPrompt(sendCtx, live, delivery.Attachment.Chat.Generation, p, func(callCtx context.Context, actual sessionhost.Connection, params acp.PromptParams, out any) error {
				if actual != conn {
					return errors.New("the prepared provider connection changed")
				}
				dispatch, ok := actual.(sessionhost.PromptDispatcher)
				if !ok {
					return errors.New("the provider cannot report prompt dispatch")
				}
				return dispatch.PromptWithDispatch(callCtx, params, out, func() {
					select {
					case done <- outcome{status: foundation.SwitchSendAccepted}:
					default:
					}
				})
			})
			status := foundation.SwitchSendRejected
			if called {
				status = foundation.SwitchSendUnknown
			}
			select {
			case done <- outcome{status: status, err: err}:
			default:
			}
		}) {
			return foundation.SwitchSendRejected, errors.New("turn admission is closed")
		}
		select {
		case result := <-done:
			resumeWaiting = result.status == foundation.SwitchSendAccepted
			return result.status, result.err
		case <-sendCtx.Done():
			return foundation.SwitchSendUnknown, sendCtx.Err()
		}
	}
	return host, release
}

// A reopen-only setting creates a new provider attachment on the same logical
// chat. Validation and allocation finish before the active attachment changes.
func (a *App) foundationReopenWith(ws, id, option string, value json.RawMessage) (SessionInfo, error) {
	chat, err := a.foundationSwitchChat(id)
	if err != nil {
		return SessionInfo{}, err
	}
	if !layout.SamePath(ws, chat.Workspace) {
		return SessionInfo{}, errors.New("the chat belongs to another workspace")
	}
	live := a.session(id)
	if live == nil || !live.Open() || live.Working() || live.Switching() {
		return SessionInfo{}, errors.New("wait for this chat to be idle before changing that setting")
	}
	chosen := map[string]json.RawMessage{}
	offered := false
	for _, current := range live.Options() {
		chosen[current.ID] = append(json.RawMessage(nil), current.CurrentValue...)
		offered = offered || current.ID == option
	}
	if !offered {
		return SessionInfo{}, errors.New("the provider no longer offers that setting")
	}
	if _, ok := optionValue(value); !ok {
		return SessionInfo{}, errors.New("choose a value the agent offers")
	}
	chosen[option] = append(json.RawMessage(nil), value...)
	encoded, err := json.Marshal(chosen)
	if err != nil {
		return SessionInfo{}, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	host, release := a.foundationSwitchHost(ctx, id, chosen, nil, true, nil)
	defer release()
	if _, err = a.foundation.Switch(ctx, foundation.SwitchRequest{ChatID: id, Provider: chat.Provider, ExpectedGeneration: chat.Generation, Options: encoded}, host); err != nil {
		return SessionInfo{}, err
	}
	return a.session(id).InfoVersioned(), nil
}
