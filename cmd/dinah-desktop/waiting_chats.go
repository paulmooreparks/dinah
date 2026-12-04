package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"studio/internal/sessionhost"
)

type waitingChatsStore struct {
	Version int                                `json:"version"`
	Items   map[string]sessionhost.WakeFailure `json:"items"`
}

func decodeWaitingChats(data []byte) (waitingChatsStore, error) {
	var store waitingChatsStore
	if len(data) > maxNotificationStore {
		return store, errors.New("waiting-chat recovery state exceeds 32 MiB")
	}
	if err := json.Unmarshal(data, &store); err != nil {
		return store, err
	}
	if store.Version != 1 || store.Items == nil {
		return store, errors.New("unsupported waiting-chat recovery state")
	}
	for origin, item := range store.Items {
		if origin == "" || len(origin) > 512 || item.Route.Origin != origin || item.Route.Target == "" || !filepath.IsAbs(item.Route.Cwd) || !notificationID.MatchString(item.Attempt) || item.Created.IsZero() || len(item.Error) > 65536 {
			return store, errors.New("invalid waiting-chat recovery record")
		}
		if item.Observed != nil && (item.Observed.Origin != origin || item.Observed.Target == "" || !filepath.IsAbs(item.Observed.Cwd)) {
			return store, errors.New("invalid observed waiting-chat route")
		}
		switch item.Stage {
		case "opening", "failed", "routing-recovery":
		default:
			return store, errors.New("unsupported waiting-chat recovery stage")
		}
	}
	return store, nil
}

func readWaitingChats() (map[string]sessionhost.WakeFailure, error) {
	data, err := readStateFile(filepath.Join(configDir(), "waiting-chats.json"))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]sessionhost.WakeFailure{}, nil
	}
	if err != nil {
		return nil, err
	}
	store, err := decodeWaitingChats(data)
	return store.Items, err
}

func writeWaitingChats(items map[string]sessionhost.WakeFailure) error {
	data, err := json.Marshal(waitingChatsStore{1, items})
	if err != nil {
		return err
	}
	if _, err := decodeWaitingChats(data); err != nil {
		return err
	}
	return writeValidatedStateFile(filepath.Join(configDir(), "waiting-chats.json"), data, func(previous []byte) error { _, err := decodeWaitingChats(previous); return err })
}

// heldRecipientsAt returns the bus recipients that the waiting-chat records
// in stateDir hold, the same recipients for which WakeAttempts.DeliveryHeld
// stops automatic delivery. The bus helper runs in its own process, so it
// reads the file the window writes each time a receipt asks. A file that is
// missing holds nobody. A file that cannot be read or decoded gives nil, and
// the receipt then says nothing about holds, since the helper cannot tell
// which chats are affected; the window's Notifications show that failure.
func heldRecipientsAt(stateDir string) func() map[string]bool {
	return func() map[string]bool {
		data, err := readStateFile(filepath.Join(stateDir, "waiting-chats.json"))
		if errors.Is(err, os.ErrNotExist) {
			return map[string]bool{}
		}
		if err != nil {
			return nil
		}
		store, err := decodeWaitingChats(data)
		if err != nil {
			return nil
		}
		out := map[string]bool{}
		for _, item := range store.Items {
			if item.Route.Recipient != "" {
				out[item.Route.Recipient] = true
			}
		}
		return out
	}
}

func (a *App) waitingRoute(origin, cwd string) (sessionhost.WakeRoute, error) {
	if a.foundation != nil {
		_, current, err := a.foundation.ContinuationIdentity(context.Background(), origin)
		if err != nil {
			return sessionhost.WakeRoute{}, err
		}
		c, err := a.foundation.Chat(context.Background(), current)
		if err != nil {
			return sessionhost.WakeRoute{}, err
		}
		provider, err := a.savedSessionProvider(current)
		if err != nil {
			return sessionhost.WakeRoute{}, err
		}
		recipient := a.knownBusID(current)
		if recipient == "" {
			return sessionhost.WakeRoute{}, errors.New("the waiting chat is not known on the bus")
		}
		return sessionhost.WakeRoute{Origin: origin, Target: current, Recipient: recipient, TargetRecipient: recipient, Cwd: c.Workspace, Provider: provider, Title: c.Title}, nil
	}
	if a.removedChat(origin) {
		return sessionhost.WakeRoute{}, errors.New("this chat was removed")
	}
	if a.transferHeld(origin, "") {
		return sessionhost.WakeRoute{}, errors.New("the chat has an unfinished continuation transfer; review saved-history recovery")
	}
	target, err := a.ResolveSessionContinuation(origin)
	resolutionError := ""
	if err != nil {
		resolutionError = err.Error()
		target = origin
	}
	if target == "" {
		target = origin
	}
	if live := a.session(target); live != nil && live.Open() && !live.Parked() && live.Cwd() != "" {
		cwd = live.Cwd()
	} else if workspace, err := sessionhost.ReadTranscriptWorkspace(configDir(), target); err == nil && workspace != "" {
		cwd = workspace
	}
	if cwd == "" {
		return sessionhost.WakeRoute{}, errors.New("the waiting chat's workspace is unavailable; review its saved history")
	}
	provider, err := a.savedSessionProvider(target)
	if err != nil {
		return sessionhost.WakeRoute{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	recipient := a.chatRecipientLocked(origin)
	if recipient == "" {
		tr := a.settings.ChatTransfers[origin]
		if destination, _, ok := committedDestination(&a.settings, origin, tr.Recipient); ok && destination == target {
			recipient = tr.Recipient
		}
	}
	return sessionhost.WakeRoute{Origin: origin, Target: target, Recipient: recipient, TargetRecipient: a.chatRecipientLocked(target), Cwd: cwd, Provider: provider, Title: a.chatTitleLocked(target), RoutingError: resolutionError}, nil
}

// OpenWaitingSession joins only the generation issued by the wake owner. It is
// used by both the page and fallback rather than opening the requested alias.
func (a *App) OpenWaitingSession(origin, attempt string) (SessionInfo, error) {
	// A chat switched to another program and closed before its first message
	// has never been prompted, so it is continued from its saved history in a
	// new session (beforeNativeOpen). That cannot happen while the delivery
	// attempt that opens it is running (recoverNativeSession), so the attempt
	// records a failure and the continuation follows below, a few seconds
	// later. The failure is not shown while this call is still putting it
	// right; it is shown if the call ends with it.
	a.waitingOpens.Store(origin, true)
	defer a.waitingOpens.Delete(origin)
	info, err := a.busCoordinator().OpenDeliveryAttempt(origin, attempt)
	var missing *missingNativeError
	if errors.As(err, &missing) && missing.detail.Recoverable {
		id := missing.detail.SessionID
		r, recordErr := a.nativeRecord(id)
		if recordErr != nil {
			return SessionInfo{}, errors.Join(err, recordErr)
		}
		if !r.LastFailed && (r.Refused || !r.Prompted) {
			if workspace, readErr := sessionhost.ReadTranscriptWorkspace(configDir(), id); readErr == nil {
				info, err = a.recoverNativeSession(workspace, id, missing.detail.Provider)
				if err == nil {
					if s := a.session(info.ID); s != nil {
						a.mu.Lock()
						if !a.runtime.HasWindowLocked(info.ID) {
							s.ConnectedBackground(a.wakeClock())
						}
						a.mu.Unlock()
						sessionhost.EmitSession(a.emit, s)
						info = s.InfoVersioned()
					}
				}
			}
		}
	}
	a.emit("notification:delivery", nil)
	return info, err
}

// RetryWaitingSession is an explicit person action. Routing conflicts remain
// blocked by the same ownership check even when retry was requested.
func (a *App) RetryWaitingSession(origin string) (SessionInfo, error) {
	info, err := a.busCoordinator().RetryDelivery(origin)
	a.emit("notification:delivery", nil)
	return info, err
}

func (a *App) ReloadWaitingChatState() error {
	err := a.busCoordinator().ReloadWaitingState()
	a.emit("notification:delivery", nil)
	return err
}

// These cards are derived from durable recovery state, so age/capacity pruning
// and bus read receipts cannot remove an unresolved waiting-delivery problem.
func (a *App) waitingChatNotifications() ([]Notification, error) {
	records, err := a.busCoordinator().WaitingFailures()
	if err != nil {
		return []Notification{{ID: "waiting_store_error", Kind: "delivery-store-error", Severity: "error", Title: "Waiting-chat recovery state could not be read", Body: "Automatic bus delivery is paused because its recovery state is unavailable. Ordinary notifications remain available. Repair or restore waiting-chats.json, then reload recovery state.", Details: []string{err.Error()}, Created: a.wakeClock().UTC()}}, nil
	}
	out := []Notification{}
	for origin, record := range records {
		if _, _, active := a.busCoordinator().CurrentDeliveryAttempt(origin); record.Stage == "opening" && active {
			continue
		}
		if _, opening := a.waitingOpens.Load(origin); opening {
			continue
		}
		r := record.Route
		target := r
		if record.Observed != nil {
			target = *record.Observed
		}
		name := target.Title
		if name == "" {
			name = target.Target
		}
		if record.Stage == "routing-recovery" {
			record.Error += " Recover the original saved chat to preserve its waiting recipient. The separate continuation keeps its own recipient and history. Reviewing history alone does not deliver these messages."
		}
		out = append(out, Notification{ID: recoveryIncidentID(origin, r.Recipient), Kind: "delivery-failure", Severity: "error", Title: "Messages are waiting for " + name, Body: record.Error, SessionID: target.Target, SessionTitle: name, Workspace: target.Cwd, Provider: target.Provider, Created: record.Created, Lead: origin, RetryAllowed: record.Stage != "routing-recovery" && r.Recipient != "" && r.Recipient == r.TargetRecipient, Details: []string{fmt.Sprintf("Original chat: %s; recipient: %s", origin, r.Recipient), fmt.Sprintf("Original target: %s; recipient: %s", r.Target, r.TargetRecipient), fmt.Sprintf("Actual target: %s; recipient: %s", target.Target, target.TargetRecipient), "All pending messages are retained. Review the saved chat's recovery controls. Stage: " + record.Stage}})
	}
	return out, nil
}

func recoveryIncidentID(origin, recipient string) string {
	key := "recipient:" + recipient
	if recipient == "" {
		key = "source:" + origin
	}
	sum := sha256.Sum256([]byte(key))
	return "waiting_" + hex.EncodeToString(sum[:])
}
