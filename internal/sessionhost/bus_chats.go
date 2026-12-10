package sessionhost

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"studio/internal/applet/broker"
	"studio/internal/bus"
	"studio/internal/bushost"
)

//go:embed bus_chats.go
var BusChatsSource []byte

// A message that asks a chat to answer, such as a mention in a group chat,
// a message sent to the chat itself, or a reply it waits for, reaches the
// chat even when the chat is not connected to its agent
// (docs/plans/group-chats.md, Closed chats). The watcher looks for such
// messages at every round (bus.Waking) and connects the chat they wait for;
// once the chat is open, the watcher delivers them as it delivers any
// message (ringChat). Because the messages wait on the bus, a restart pokes
// the chats they wait for at the watcher's first round. Another chat's
// question is such a message, sent to the chat itself; once the chat is
// open, the invocation that asked it delivers it (chat_ask.go).
//
// Dinah connects a chat through the page, by the path that Reconnect Now
// takes (app.js, reconnectChat), so a chat whose window was restored with
// the layout and waits at the prompt to reconnect keeps its saved copy in
// sight while its agent replays, and reports a failure in that window as
// the prompt does. A chat with no window is opened the same way without
// one, and is then open in the background. The page says which chats have
// a window (ChatWindows), and nothing is connected until it has said so
// once, so a window being restored at startup is never mistaken for a
// closed chat.
//
// At most backgroundSlots chats are open in the background at once, or
// being opened there; the rest queue in the order their messages came and
// open as slots free, so a message to a large group cannot start a crowd of
// agents. A chat that has been idle for BackgroundYield frees its slot for
// one that is queued. A chat open in the background closes itself backgroundIdle after
// its last turn ends, unless the person has opened its window by then,
// which makes it an ordinary open chat. Neither limit touches a chat's
// membership of a group: its messages wait for it as they wait for any
// closed member. A chat that fails to connect is not asked again until a
// newer message wakes it, and its messages keep waiting. An opening that ends
// without a failure and without the chat taking its message is made again,
// with a growing wait (bushost.RetryCap), and a sender whose message has
// waited WakeNoticeWait for a chat that is not open is told (wake_unopened.go).

const BackgroundIdle = 30 * time.Minute

// BackgroundYield is how long a chat open in the background has to have been
// idle before it gives its place to a chat that a message waits for. Without
// it a chat that had finished its work kept its place for BackgroundIdle, and
// with every place taken a message to a fourth closed chat opened nothing
// and said nothing (docs/plans/closed-member-not-woken.md). The chat that
// yields is parked, as an idle one is, and its next message opens it again.
// The minute keeps a chat that is between the turns of one exchange open.
const BackgroundYield = time.Minute

// BusChats coordinates session bus activity using the existing runtime authority.
// It owns no bus handle or watcher and must not be copied after use.
type BusChats struct {
	mu      *sync.Mutex
	runtime *Runtime
	host    BusChatsHost
	// retries holds the results that could not be queued yet, and when each is tried again (bus_results.go).
	retries resultRetries
	// waiting are the chats a message waits for that have no place in the
	// background, each noted in the log once; mu guards it.
	waiting      map[string]bool
	waitNotified map[string]map[string]bool
	// skips are the chats a message asking them to answer waits for that the
	// wake pass did not open, each written in the log once per reason after
	// WakeSkipWait (wake_skips.go); mu guards it.
	skips wakeSkips
	// held is why the whole wake pass opened no chat, written once after
	// WakeSkipWait (wake_skips.go); only the wake pass uses it.
	held wakeHold
	// unopened are the chats a message waits for that are not open, for
	// telling their senders (wake_unopened.go); mu guards it.
	unopened wakeUnopened
}

type BusChatsHost struct {
	// BackgroundLimitLocked reads settings under the shared runtime mutex.
	BackgroundLimitLocked func() int
	Removed               func(string) bool
	DeliveryHeld          func(string, string) bool
	WakeAttempts          *WakeAttempts
	ResolveWake           func(string, string) (WakeRoute, error)
	OpenDeliveryChat      func(WakeRoute) (Info, error)
	ResultBroker          func() (*broker.Broker, error)
	SavedBusIdentity      func(string) string
	TurnIO                func() *TurnIO
	AgentPerson           func() string
	CanSteer              func(string, []Attachment) bool
	BusPictures           func(*Conversation, []bus.Message) ([]Attachment, string)
	PreparePrompt         func(*Conversation, string, []Attachment) (Prompt, error)
	AskPrompt             func(string, string) string
	EnsureBusChat         func(BusAskTarget) (string, error)
	BusService            func() *bushost.Service
	EndClosed             func()
	HoldingTurns          func() error
	ChatOfBus             func(string) string
	// HiddenLocked is called under the shared state mutex and must not re-enter it.
	HiddenLocked        func(string) bool
	Clock               func() time.Time
	AllocateBusIdentity func(string) string
	SaveBusIdentity     func(string, string)
	ShownTitle          func(*Conversation) string
	Emit                func(string, any)
	Log                 func(string, string, ...any)
	// OpenChat opens a chat in the engine without the page, as the page does
	// when it is asked to connect one. ConnectGrace is how long the page is
	// given to do so before the engine opens the chat itself; zero leaves the
	// chat to the page alone.
	// ConnectFailed is called when a chat could not be connected for the messages waiting for it.
	ConnectFailed func(chat string, err error)
	OpenChat      func(chat, cwd string) error
	ConnectGrace  time.Duration
}

func NewBusChats(mu *sync.Mutex, runtime *Runtime, host BusChatsHost) *BusChats {
	return &BusChats{mu: mu, runtime: runtime, host: host}
}

func (a *BusChats) session(id string) *Conversation {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runtime.ConversationLocked(id)
}

func (a *BusChats) ConnectFailedSince(chat string, since time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runtime.FailedSinceLocked(chat, since)
}

func (a *BusChats) ChatWindows(ids []string) {
	a.mu.Lock()
	a.runtime.SetWindowsLocked(ids)
	a.mu.Unlock()
	for _, id := range ids {
		s := a.session(id)
		if s == nil {
			continue
		}
		a.Unpark(s)
		changed := s.WindowOpened()
		if changed {
			EmitSession(a.host.Emit, s)
		}
	}
}

func (a *BusChats) HasWindow(chat string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runtime.HasWindowLocked(chat)
}

// ConnectWaking consumes a watcher-borrowed bus synchronously and retains no handle.
func (a *BusChats) ConnectWaking(ctx context.Context, b *bus.Bus) {
	if a.host.BackgroundLimitLocked != nil {
		a.mu.Lock()
		a.runtime.SetBackgroundLimitLocked(a.host.BackgroundLimitLocked())
		a.mu.Unlock()
	}
	a.CloseIdleBackground()
	a.host.EndClosed()
	a.mu.Lock()
	known := a.runtime.WindowsKnownLocked()
	a.mu.Unlock()
	// While the window waits to restart, no chat is opened for a message;
	// the messages wait for the reopened window (update.go). A hold that
	// lasts is a problem the log keeps, as is its end.
	var held string
	if !known {
		held = "the page has not said which chats have windows"
	} else if err := a.host.HoldingTurns(); err != nil {
		held = err.Error()
	}
	if line, ok := a.held.note(a.host.Clock(), held); ok && a.host.Log != nil {
		a.host.Log("warn", "%s", line)
	}
	if held != "" {
		return
	}
	a.queueWarm(ctx, b)
	wakes, err := b.Waking(ctx)
	if err != nil {
		a.host.Log("error", "looking for chats to wake: %v", err)
		return
	}
	now := a.host.Clock()
	var reconnect []bushost.Decision
	paths := map[string]string{}
	a.mu.Lock()
	a.runtime.ExpireWakeLocked(now)
	a.mu.Unlock()
	waitingChats := map[string]bool{}
	var skipLines []string
	skip := func(chat, reason string, s *Conversation, status string) {
		if line, ok := a.skips.note(now, chat, reason, wakeState(s, status)); ok {
			skipLines = append(skipLines, line)
		}
	}
	for _, w := range wakes {
		chat := a.host.ChatOfBus(w.Session)
		if chat == "" {
			// Written under the bus address, which is all there is.
			waitingChats[w.Session] = true
			a.mu.Lock()
			skip(w.Session, "its bus address is no chat of this window", nil, "")
			a.mu.Unlock()
			continue
		}
		waitingChats[chat] = true
		if a.host.DeliveryHeld != nil && a.host.DeliveryHeld(chat, w.Session) {
			a.mu.Lock()
			skip(chat, "its delivery is held while the chat switches provider or recovers", a.runtime.ConversationLocked(chat), "")
			a.mu.Unlock()
			continue
		}
		if a.host.WakeAttempts != nil && a.host.WakeAttempts.DeliveryHeld(chat, w.Session) {
			a.mu.Lock()
			skip(chat, "its delivery is held because an earlier opening of the chat was not confirmed", a.runtime.ConversationLocked(chat), "")
			a.mu.Unlock()
			continue
		}
		a.mu.Lock()
		hidden := a.host.HiddenLocked(chat)
		open, working := false, false
		current := a.runtime.ConversationLocked(chat)
		if current != nil {
			state := current.State()
			open = state.Open && !state.Parked
			working = state.Working
		}
		if !hidden && !open {
			paths[chat] = w.WorkspacePath
		}
		decision, connect := a.runtime.ConsiderWakeLocked(chat, w.WorkspacePath, w.Newest, hidden, now)
		if connect {
			reconnect = append(reconnect, decision)
		} else {
			status := a.runtime.WakeStatusLocked(chat, w.Newest)
			switch {
			case hidden:
				skip(chat, "the chat is hidden", current, status)
			case open && working:
				skip(chat, "the chat is open and working, so the message waits for its turn to end or for steering", current, status)
			case open:
				skip(chat, "the chat is open and idle but has not taken the message", current, status)
			case status == "opening":
				skip(chat, "an opening of the chat is still running", current, status)
			case status == "tried":
				skip(chat, "an opening was made for this message and the chat has not taken it", current, status)
			case status == "queued":
				// Waiting for a place is written down by noteWaiting.
			default:
				skip(chat, "the chat was not considered for opening", current, status)
			}
		}
		a.mu.Unlock()
	}
	a.mu.Lock()
	a.skips.keep(waitingChats)
	a.mu.Unlock()
	if a.host.Log != nil {
		// A message left waiting for a minute is a problem, which a log
		// kept at the "problems" level keeps.
		for _, line := range skipLines {
			a.host.Log("warn", "%s", line)
		}
	}
	for _, d := range reconnect {
		a.noteRetry(d)
		a.AskToConnect(d.Chat, d.Path, false)
	}
	a.yieldIdleBackground(paths)
	a.OpenQueued(paths)
	a.noteWaiting(ctx, b, paths)
	a.noteUnopened(ctx, b, paths)
	a.openWarm()
}

// yieldIdleBackground parks the chats open in the background that have been
// idle for BackgroundYield, longest idle first, as many as there are chats
// that a message waits for and that have no place to open in. A chat that
// is working, or has work of its own running, keeps its place.
func (a *BusChats) yieldIdleBackground(paths map[string]string) {
	now := a.host.Clock()
	a.mu.Lock()
	need := a.runtime.WakeShortfallLocked(paths)
	var idle []*Conversation
	if need > 0 {
		for _, s := range a.runtime.ConversationsLocked() {
			if s.UsesBackgroundSlot() && s.IdleBackground(now, BackgroundYield) {
				idle = append(idle, s)
			}
		}
	}
	a.mu.Unlock()
	sort.Slice(idle, func(i, j int) bool { return idle[i].IdleSince().Before(idle[j].IdleSince()) })
	for i := 0; i < len(idle) && i < need; i++ {
		a.host.Log("info", "chat %s was idle in the background and is closed, so that a chat with a message waiting can open in its place", idle[i].ID())
		a.Park(idle[i])
	}
}

// noteWaiting writes in the log, once for each chat, that a message waits for
// a chat that could not be opened because every place in the background is
// taken by a chat that is working, and which chats those are.
func (a *BusChats) noteWaiting(ctx context.Context, b *bus.Bus, paths map[string]string) {
	a.mu.Lock()
	queued := a.runtime.WaitingWakesLocked(paths)
	var fresh []string
	now := map[string]bool{}
	for _, chat := range queued {
		now[chat] = true
		if !a.waiting[chat] {
			fresh = append(fresh, chat)
		}
	}
	a.waiting = now
	for chat := range a.waitNotified {
		if !now[chat] {
			delete(a.waitNotified, chat)
		}
	}
	limit := a.runtime.BackgroundLimitLocked()
	var holders []string
	if len(fresh) > 0 {
		for _, s := range a.runtime.ConversationsLocked() {
			if s.UsesBackgroundSlot() {
				holders = append(holders, s.ID())
			}
		}
	}
	a.mu.Unlock()
	sort.Strings(holders)
	for _, chat := range fresh {
		a.host.Log("warn", "chat %s has a message waiting and was not opened: all %d places in the background are taken by chats that are working (%s); it opens when one of them is idle", chat, limit, strings.Join(holders, ", "))
	}
	// Query every waiting chat so a new sender also learns why its message
	// waits. A successful notice is retained for the whole waiting episode.
	for _, chat := range queued {
		if a.host.SavedBusIdentity == nil {
			continue
		}
		target := a.host.SavedBusIdentity(chat)
		if target == "" {
			continue
		}
		senders, err := b.WakeSenders(ctx, target)
		if err != nil {
			a.host.Log("error", "finding senders of waiting chat %s: %v", chat, err)
			continue
		}
		for _, sender := range senders {
			a.mu.Lock()
			notified := a.waitNotified[chat][sender.Session]
			a.mu.Unlock()
			if notified {
				continue
			}
			title := chat
			if session, err := b.Session(ctx, target); err == nil {
				title = session.Display()
			}
			if err := b.NotifyWakeWaiting(ctx, target, title, sender, limit); err != nil {
				a.host.Log("error", "notifying sender of waiting chat %s: %v", chat, err)
				continue
			}
			a.mu.Lock()
			if a.waitNotified == nil {
				a.waitNotified = map[string]map[string]bool{}
			}
			if a.waitNotified[chat] == nil {
				a.waitNotified[chat] = map[string]bool{}
			}
			a.waitNotified[chat][sender.Session] = true
			a.mu.Unlock()
		}
	}
}

// WaitingForPlace reports whether a message waits for the chat and it has
// not been opened because every place in the background is taken.
func (a *BusChats) WaitingForPlace(chat string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.waiting[chat]
}

// queueWarm makes the one pass, after the window has started, that queues the
// chats of groups to open in the background ahead of any message: those of
// the groups with a message in the last bushost.WarmWithin, most active group
// first. Hidden chats, chats with windows (the layout restores those) and
// chats already open are left out, and the scheduler keeps at most
// bushost.WarmChats of the rest (docs/plans/group-reopen.md). A pass that
// cannot read the groups is made again at the next look.
func (a *BusChats) queueWarm(ctx context.Context, b *bus.Bus) {
	a.mu.Lock()
	warmed := a.runtime.WarmedLocked()
	a.mu.Unlock()
	if warmed {
		return
	}
	chats, err := b.GroupChats(ctx, a.host.Clock().Add(-bushost.WarmWithin))
	if err != nil {
		a.host.Log("error", "looking for group chats to open at start: %v", err)
		return
	}
	var queue []bushost.Decision
	seen := map[string]bool{}
	for _, g := range chats {
		chat := a.host.ChatOfBus(g.Session)
		if chat == "" || seen[chat] {
			continue
		}
		seen[chat] = true
		a.mu.Lock()
		// A chat with a window is warmed too unless it is already open: the
		// layout restores the window with the saved copy only, and nothing
		// else opens the chat until the person types.
		skip := a.host.HiddenLocked(chat) || (a.runtime.HasWindowLocked(chat) && a.runtime.ConversationLocked(chat) != nil)
		a.mu.Unlock()
		if skip {
			continue
		}
		queue = append(queue, bushost.Decision{Chat: chat, Path: g.WorkspacePath, Background: true})
	}
	a.mu.Lock()
	a.runtime.QueueWarmLocked(queue)
	a.mu.Unlock()
}

// openWarm starts the connects of the queued group chats that the limit on
// connecting at a time allows.
func (a *BusChats) openWarm() {
	for {
		a.mu.Lock()
		decision, ok := a.runtime.NextWarmLocked(a.host.Clock())
		a.mu.Unlock()
		if !ok {
			return
		}
		a.AskToConnect(decision.Chat, decision.Path, true)
	}
}

func (a *BusChats) OpenQueued(paths map[string]string) {
	now := a.host.Clock()
	for {
		a.mu.Lock()
		decision, ok := a.runtime.NextWakeLocked(paths, now)
		a.mu.Unlock()
		if !ok {
			return
		}
		a.noteRetry(decision)
		a.AskToConnect(decision.Chat, decision.Path, decision.Background)
	}
}

// noteRetry writes in the log that a chat is opened again for a message that
// an earlier opening did not deliver (bushost.RetryCap).
func (a *BusChats) noteRetry(d bushost.Decision) {
	if d.Retry > 0 && a.host.Log != nil {
		a.host.Log("warn", "chat %s still has a message asking it to answer after %d opening(s) for it ended without opening the chat or reporting a failure, so it is opened again", d.Chat, d.Retry)
	}
}

func (a *BusChats) AskToConnect(chat, cwd string, background bool) {
	if a.host.WakeAttempts != nil {
		route, err := a.host.ResolveWake(chat, cwd)
		if err != nil {
			a.completeWake(chat, err)
			return
		}
		id, fresh, err := a.host.WakeAttempts.Begin(route, false)
		if err != nil {
			a.completeWake(chat, err)
			return
		}
		if !fresh {
			if a.host.Log != nil {
				a.host.Log("warn", "chat %s was not opened for its waiting messages because an earlier opening of it (%s) is still running", chat, id)
			}
			return
		}
		if s := a.session(route.Target); s != nil && s.Parked() {
			_, _ = a.OpenDeliveryAttempt(chat, id)
			return
		}
		a.host.Emit("chat:connect", map[string]any{"sessionId": route.Target, "cwd": route.Cwd, "background": background, "deliveryOrigin": chat, "deliveryAttempt": id, "provider": route.Provider, "title": route.Title})
		if a.host.ConnectGrace > 0 {
			time.AfterFunc(a.host.ConnectGrace, func() { _, _ = a.OpenDeliveryAttempt(chat, id) })
		}
		return
	}
	if s := a.session(chat); s != nil {
		parked := s.Parked()
		if parked {
			a.Unpark(s)
			a.Connected(chat, nil)
			return
		}
	}
	a.host.Emit("chat:connect", map[string]any{"sessionId": chat, "cwd": cwd, "background": background})
	// A window the page restored may not act on the request, and nothing asks
	// again until a newer message arrives, so a chat the page has not opened
	// within the grace is opened here (docs/plans/group-reopen.md).
	if a.host.OpenChat != nil && a.host.ConnectGrace > 0 {
		time.AfterFunc(a.host.ConnectGrace, func() { a.openIfStillClosed(chat, cwd) })
	}
}

// openIfStillClosed opens a chat the page was asked to connect and did not.
// A chat that is open, or being opened, by then is left to the page.
func (a *BusChats) openIfStillClosed(chat, cwd string) {
	if a.session(chat) != nil {
		return
	}
	a.host.Log("info", "the window did not open chat %s for its waiting messages, so it is opened without the window", chat)
	if err := a.host.OpenChat(chat, cwd); err != nil {
		a.host.Log("error", "chat %s could not be opened for its waiting messages: %v", chat, err)
	}
}

func (a *BusChats) Connected(chat string, err error) {
	if a.host.WakeAttempts != nil && a.host.WakeAttempts.ActiveTarget(chat) {
		return
	}
	a.completeWake(chat, err)
}

func (a *BusChats) completeWake(chat string, err error) {
	now := a.host.Clock()
	a.mu.Lock()
	changed, asked := a.runtime.CompleteWakeLocked(chat, err, now)
	a.mu.Unlock()
	if !asked {
		return
	}
	if err != nil {
		a.host.Log("error", "chat %s could not be connected for the messages waiting for it, which keep waiting: %v", chat, err)
		if a.host.ConnectFailed != nil {
			a.host.ConnectFailed(chat, err)
		}
		return
	}
	if changed != nil {
		EmitSession(a.host.Emit, changed)
	}
}

func (a *BusChats) OpenDeliveryAttempt(origin, id string) (Info, error) {
	if a.host.WakeAttempts == nil {
		return Info{}, fmt.Errorf("waiting-chat attempts are unavailable")
	}
	var target string
	info, err, owner := a.host.WakeAttempts.Open(origin, id, func(route WakeRoute) (WakeRoute, error) { return a.host.ResolveWake(route.Origin, route.Cwd) }, func(route WakeRoute) (Info, error) {
		target = route.Target
		a.mu.Lock()
		a.runtime.BeginDeliveryOpenLocked(id, origin, target)
		a.mu.Unlock()
		return a.host.OpenDeliveryChat(route)
	})
	if errors.Is(err, errWakeRetired) && a.host.Log != nil {
		a.host.Log("warn", "chat %s was not opened for its waiting messages: its opening %s was retired before it ran", origin, id)
	}
	if owner {
		a.completeWake(origin, err)
		a.mu.Lock()
		a.runtime.EndDeliveryOpenLocked(id)
		// An opening can fail after publishing a live conversation. It is
		// still windowless, and may now become idle.
		if err != nil && target != "" {
			if s := a.runtime.ConversationLocked(target); s != nil && s.Info().InBackground {
				s.ConnectedBackground(a.host.Clock())
			}
		}
		a.mu.Unlock()
		if err == nil {
			a.mu.Lock()
			s := a.runtime.ConversationLocked(info.ID)
			if s != nil && !a.runtime.HasWindowLocked(info.ID) {
				s.ConnectedBackground(a.host.Clock())
			}
			a.mu.Unlock()
			if s != nil {
				EmitSession(a.host.Emit, s)
			}
		}
	}
	return info, err
}

func (a *BusChats) CurrentDeliveryAttempt(target string) (string, string, bool) {
	if a.host.WakeAttempts == nil {
		return "", "", false
	}
	return a.host.WakeAttempts.Current(target)
}

func (a *BusChats) RetryDelivery(origin string) (Info, error) {
	if a.host.WakeAttempts == nil {
		return Info{}, fmt.Errorf("waiting-chat attempts are unavailable")
	}
	records, err := a.host.WakeAttempts.Snapshot()
	if err != nil {
		return Info{}, err
	}
	previous, ok := records[origin]
	if !ok {
		return Info{}, fmt.Errorf("this waiting-chat recovery record is no longer current")
	}
	route, err := a.host.ResolveWake(origin, previous.Route.Cwd)
	if err != nil {
		return Info{}, err
	}
	id, _, err := a.host.WakeAttempts.Begin(route, true)
	if err != nil {
		return Info{}, err
	}
	return a.OpenDeliveryAttempt(origin, id)
}

func (a *BusChats) WaitingFailures() (map[string]WakeFailure, error) {
	return a.host.WakeAttempts.Snapshot()
}

func (a *BusChats) ReloadWaitingState() error { return a.host.WakeAttempts.Reload() }

func (a *BusChats) ReleaseCommittedRecovery(origin, recipient string) error {
	return a.host.WakeAttempts.ReleaseCommitted(origin, recipient)
}

// ConfirmRunning is called when s takes a turn of its own. A chat that is in
// the runtime as itself, open, and on the bus under its own identity is shown
// to be running in this process, so a hold left by an opening that was never
// confirmed for that chat and that identity is retired (WakeAttempts.
// ConfirmRunning gives the conditions and why a turn still never starts
// twice). A hold whose recipient differs from the chat's identity stays.
func (a *BusChats) ConfirmRunning(s *Conversation) {
	if a.host.WakeAttempts == nil || s == nil {
		return
	}
	state := s.State()
	a.mu.Lock()
	live := a.runtime.ConversationLocked(s.ID()) == s
	a.mu.Unlock()
	if !live || !state.Open || state.BusID == "" {
		return
	}
	released, err := a.host.WakeAttempts.ConfirmRunning(s.ID(), state.BusID)
	if err != nil {
		if a.host.Log != nil {
			a.host.Log("error", "chat %s took a turn, but its held delivery could not be released: %v", s.ID(), err)
		}
		return
	}
	if len(released) == 0 {
		return
	}
	sort.Strings(released)
	if a.host.Log != nil {
		a.host.Log("info", "chat %s took a turn of its own, so the delivery held for it by an unconfirmed opening (%s) is released", s.ID(), strings.Join(released, ", "))
	}
	if a.host.Emit != nil {
		a.host.Emit("notification:delivery", nil)
	}
}

func (a *BusChats) RemoveRecoveryRecipient(origin, recipient string) error {
	return a.host.WakeAttempts.RemoveRecipient(origin, recipient)
}

func (a *BusChats) CloseIdleBackground() {
	now := a.host.Clock()
	a.mu.Lock()
	var idle []*Conversation
	for _, s := range a.runtime.ConversationsLocked() {
		if s.IdleBackground(now, BackgroundIdle) {
			idle = append(idle, s)
		}
	}
	a.mu.Unlock()
	for _, s := range idle {
		a.Park(s)
	}
}

func (a *BusChats) Park(s *Conversation) {
	if !s.ParkAt(a.host.Clock) {
		return
	}

	a.LeaveBus(s)
	EmitSession(a.host.Emit, s)
}

func (a *BusChats) Unpark(s *Conversation) {
	if !s.Unpark() {
		return
	}

	id := a.host.AllocateBusIdentity(s.ID())
	err := a.host.BusService().With(func(b *bus.Bus) error {
		_, err := b.RegisterSession(context.Background(), id, s.Cwd(), a.host.ShownTitle(s))
		return err
	})
	if err != nil {
		a.host.Log("error", "putting chat %s back on the bus: %v", s.ID(), err)
	} else {
		a.JoinBus(s, id)
	}
	if !a.HasWindow(s.ID()) {
		s.BackgroundAt(a.host.Clock)
	}
	EmitSession(a.host.Emit, s)
}

func (a *BusChats) JoinBus(s *Conversation, id string) {
	s.JoinBus(id)
	a.host.SaveBusIdentity(s.ID(), id)
	// A chat that now has a bus identity may be the caller of a result that was waiting for one.
	a.retries.reset()
	a.PublishBusTitle(s)
}

func (a *BusChats) LeaveBus(s *Conversation) {
	id := s.LeaveBus()
	a.EndBusSession(id)
}

func (a *BusChats) PublishBusTitle(s *Conversation) {
	title := a.host.ShownTitle(s)

	id, same := s.BusTitleState(title)

	if id == "" || same {
		return
	}
	err := a.host.BusService().With(func(b *bus.Bus) error { return b.SetTitle(context.Background(), id, title) })
	if err != nil {
		a.host.Log("error", "giving chat %s its title on the bus: %v", s.ID(), err)
		return
	}
	s.PublishBusTitle(id, title)
}

func (a *BusChats) EndBusSession(id string) {
	if id == "" {
		return
	}
	_ = a.host.BusService().With(func(b *bus.Bus) error { return b.EndSession(context.Background(), id) })
}
