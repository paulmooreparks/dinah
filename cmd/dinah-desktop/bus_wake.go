package main

import (
	"studio/internal/applet/broker"
	"studio/internal/bushost"
	"studio/internal/sessionhost"
	"time"
)

const (
	backgroundSlots = bushost.BackgroundSlots
	backgroundIdle  = sessionhost.BackgroundIdle
	connectPatience = bushost.ConnectPatience
)

func (a *App) wakeClock() time.Time {
	if a.wakeNow != nil {
		return a.wakeNow()
	}
	return time.Now()
}

// ChatWindows reports the chats whose windows are open. A chat that had a
// window in the last report and has none in this one was closed by the
// person, which chatWindowClosed is told. It starts its own goroutine, so the
// page's call never waits for an agent.
func (a *App) ChatWindows(ids []string) {
	a.mu.Lock()
	known, before := a.runtime.WindowsLocked()
	a.mu.Unlock()
	a.busCoordinator().ChatWindows(ids)
	if !known {
		return
	}
	for _, id := range ids {
		delete(before, id)
	}
	for id := range before {
		a.chatWindowClosed(id)
	}
}

// backgroundUsedLocked requires the shared App.mu.
func (a *App) backgroundUsedLocked() int { return a.runtime.BackgroundUsedLocked() }

func (a *App) busCoordinator() *sessionhost.BusChats {
	a.busChatsOnce.Do(func() {
		a.busChatsService = sessionhost.NewBusChats(&a.mu, &a.runtime, sessionhost.BusChatsHost{
			BackgroundLimitLocked: func() int { return backgroundChatLimit(a.settings) },
			Removed:               a.removedChat,
			DeliveryHeld:          a.transferHeld,
			WakeAttempts:          &sessionhost.WakeAttempts{Read: a.readReconciledWaitingChats, Write: writeWaitingChats, Now: a.wakeClock},
			ResolveWake:           a.waitingRoute,
			OpenDeliveryChat: func(route sessionhost.WakeRoute) (sessionhost.Info, error) {
				info, err := a.sessionsLifecycle().OpenExact(route.Cwd, route.Target)
				a.restartChatOpened(route.Origin, route.Cwd, err)
				return info, err
			},
			BusService:   a.busHost,
			ResultBroker: func() (*broker.Broker, error) { return a.appletHostService().Broker() },
			SavedBusIdentity: func(id string) string {
				if a.foundation != nil {
					return a.knownBusID(id)
				}
				a.mu.Lock()
				defer a.mu.Unlock()
				return resultRecipient(&a.settings, id)
			},
			TurnIO: a.turnIO, AgentPerson: a.agentPerson, CanSteer: a.CanSteer,
			BusPictures: a.busPictures, PreparePrompt: a.promptFrom, AskPrompt: askPrompt,
			EnsureBusChat: func(target sessionhost.BusAskTarget) (string, error) {
				return a.busChat(BusChatRef{ID: target.SessionID, Cwd: target.Cwd, Title: target.Title})
			},
			EndClosed:    func() { a.closedSessions().EndClosed() },
			HoldingTurns: a.holdingTurns, ChatOfBus: a.chatOfBus, HiddenLocked: a.hidden,
			Clock: a.wakeClock, AllocateBusIdentity: a.busSessionID, SaveBusIdentity: a.saveBusSession,
			ShownTitle: a.shownTitle, Emit: a.emit,
			OpenChat: func(chat, cwd string) error {
				_, err := a.OpenSessionAt(cwd, chat)
				return err
			},
			ConnectGrace: a.connectGrace(),
			ConnectFailed: func(chat string, err error) {
				a.restartChatOpened(chat, "", err)
				a.relayDeliveryFailed(chat, err)
				a.emit("notification:delivery", nil)
			},
			Log: func(level, format string, args ...any) { logf("bus", level, format, args...) },
		})
	})
	return a.busChatsService
}

// connectGraceDefault is how long the page is given to open a chat it was
// asked to connect before the engine opens it.
const connectGraceDefault = 5 * time.Second

// connectGrace is the grace in force, which a test shortens.
func (a *App) connectGrace() time.Duration {
	switch {
	case a.connectGraceOverride < 0:
		return 0
	case a.connectGraceOverride > 0:
		return a.connectGraceOverride
	}
	return connectGraceDefault
}
