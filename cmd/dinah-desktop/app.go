package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"studio/internal/acp"
	"studio/internal/applet/host"
	"studio/internal/bus"
	"studio/internal/bushost"
	"studio/internal/desktopprofile"
	"studio/internal/diagrampicture"
	"studio/internal/extensions"
	"studio/internal/foundation"
	"studio/internal/layout"
	"studio/internal/pageask"
	"studio/internal/providers"
	"studio/internal/responsiveness"
	"studio/internal/sessionhost"
	"studio/internal/setup"
	"studio/internal/terminals"
	"studio/internal/workspaces"
)

// App is what the page calls. It runs one Devin process (`devin acp`) and
// any number of sessions in it, each in the workspace it was started in, and
// passes what Devin sends to the page as events. Every event about a session
// carries its sessionId:
//
//	agent:state       {state, detail}                  the Devin process: starting, ready, stopped, failed
//	agent:session     SessionInfo                      a session started, opened, changed title or state
//	agent:update      {sessionId, update}              a session/update notification
//	agent:permission  {sessionId, key, toolCall, options}  a question waiting for the person
//	agent:answered    {sessionId, key}                 the question is settled
//	agent:file        {sessionId, path, bytes}         the agent wrote a file through the app
//	agent:turn        {sessionId, stopReason, error}   a turn ended
//	agent:queue       {sessionId, queued}              the messages waiting for the turn to end
//	agent:sent        {sessionId, text, kind}          a queued or steering message went to the agent
//	agent:options     {sessionId, options}             the session's config options
type App struct {
	// standingFirst records the sessions whose standing text went with a
	// prompt (standing_instructions.go).
	standingFirst   standingSent
	foundation      *foundation.Store
	nativeStartup   *nativeStartupProbe
	startupProgress *nativeStartupProbe

	nativeRuntime          nativeRuntimeOwners
	startupHistory         startupHistoryRelease
	providerModuleSnapshot atomic.Pointer[map[string]providerModule]
	// chatCleanupMu serializes recycle finalization with full UI-state saves.
	chatCleanupMu     sync.Mutex
	chatCleanupHooks  chatCleanupAcceptanceHooks
	chatCleanupLoaded map[string]string
	// agentThreadMu serializes the archiving of a chat's thread at its agent
	// with taking it out of the archive, and with the record of both
	// (agent_threads.go).
	agentThreadMu sync.Mutex
	// windowCloses are the looks at chats whose last window the person
	// closed, which end a chat's session early where a setting asks for it
	// (agent_threads.go, chatWindowClosed). windowCloseMu guards the stop
	// channel, which shutdown closes so that no look begins or waits after
	// it. windowCloseSettle replaces windowCloseSettleDefault in a test, and
	// a negative value is no wait.
	windowCloseMu     sync.Mutex
	windowCloseStop   chan struct{}
	windowCloses      sync.WaitGroup
	windowCloseSettle time.Duration

	drawingMu       sync.Mutex
	drawingService  *diagrampicture.Service
	drawingEndpoint string
	// refused is the request each provider last refused for want of a
	// sign-in (auth.go).
	refused              refusedCalls
	diagnosticsMu        sync.Mutex
	profileMu            sync.Mutex
	membershipIndex      *logicalMembershipIndex
	membershipStamp      string
	profileServer        *desktopprofile.Server
	profileClosed        bool
	diagnosticsNext      time.Time
	responsivenessMu     sync.Mutex
	responsivenessClosed bool
	responsiveness       atomic.Pointer[responsiveness.Recorder]
	fileAccess           fileAccessRuntime
	transferRunning      sync.Map
	// waitingOpens are the chats that OpenWaitingSession is opening for their
	// waiting messages, which may include continuing them from saved history.
	// A failure recorded during that call is not shown until the call ends.
	waitingOpens sync.Map
	// pageOpens are the opens of chats the page started, whose results it is
	// sent as events (chat_opens.go).
	pageOpens chatOpens
	// leadCopies are the copies of the person's messages to members whose
	// answers are still to be copied to their leads (lead_copies.go).
	leadCopies                 sync.Map
	scopedLeadCopies           sync.Map
	leadCopyRetries            scopedLeadRetryContext
	startupErr                 error
	terminalShutdownIncomplete atomic.Bool
	// judging is the set of judges and the person's choices for them
	// (judgements.go).
	judging judging
	// replies are the suggested replies being asked for (judge_reply.go).
	replies replySuggesting
	// claudeAdapters is the installing of the Claude adapter's releases
	// (provider_claude.go).
	claudeAdapters claudeAdapterWork
	extensions     *extensions.Service
	// spentExtensions tracks the first-use notice (or explicit suppression).
	// A successful shared attempt means all callers may proceed to the provider.
	spentExtensions map[string]*extensionSpendAttempt
	// asks are the questions put to the page and not yet answered (applet_window_commands.go).
	asks             pageAsks
	nativeMu         sync.Mutex
	nativeAPI        nativeWindowAPI
	nativeRestoreMax bool
	nativeWindow     nativeWindowState
	placed           sync.Once
	exitConfirmed    bool
	exitConfirming   bool
	exitRequest      string
	// exitRequestStatus is the status exitRequest was asked with, kept for
	// PendingExitConfirmation.
	exitRequestStatus exitStatus
	exitTimer         *time.Timer
	exitWork          map[string]string
	exitCalls         int
	// exitCallNames counts the running page calls in exitCalls by method,
	// for the log when a close asks to confirm.
	exitCallNames map[string]int
	// A close that finds page calls running waits for them before it decides
	// (exit_guard.go): exitSettling while it waits, exitSettled for the close
	// that follows, exitDrained closed when the last running call ends, and
	// exitRetry, set only by tests, in place of closing the window again.
	exitSettling  bool
	exitSettled   bool
	exitDrained   chan struct{}
	exitRetry     func()
	exitPrompt    func(context.Context, exitStatus) bool
	closeRequest  string
	closeApproved bool
	closeTimer    *time.Timer
	// folderWatch watches the folders the page shows for changes on disk
	// (workspace_watch.go).
	folderWatch *folderWatch
	// sourceChanges sends the page a source kind's word that a source
	// changed where it is kept (workspace_source_changes.go).
	sourceChanges *sourceChanges
	ctx           context.Context
	mu            sync.Mutex
	settings      Settings
	// lifecycleOnce constructs the one provider lifecycle, including in fixtures.
	lifecycleOnce sync.Once
	// queueStore keeps the queued messages of chats on disk, and queueRestorer puts
	// them back (queue_restore.go).
	queueStore         *sessionhost.QueueStore
	queueRestorerMu    sync.Mutex
	queueRestorerValue *sessionhost.QueueRestorer
	// teamMu guards the numbering and the sending of the teams' strips (team_views.go).
	teamMu         sync.Mutex
	teamClockValue *sessionhost.StateClock
	teamTimer      *time.Timer
	teamSent       map[string]string
	teamClosed     bool
	teamRun        sync.Mutex
	// chatStates sends the chats' states as they change (chat_state_events.go).
	chatStates chatStateSender
	// teamSendAfter is the number of the newest bus message already looked at for the sends of team chats, and
	// teamSendSet says the first pass, which only finds where the bus is, has been made.
	// relaySweep marks handled, once as the window starts, the relays their leads took before it started (team_relays.go).
	relaySweep    sync.Once
	teamSendMu    sync.Mutex
	teamSendAfter int64
	teamSendSet   bool
	// teamsActive says some team exists or was asked about, so the strips are worth rebuilding; until then
	// nothing reads the bus for them.
	teamsActive       atomic.Bool
	providerLifecycle *sessionhost.ProviderLifecycle
	turnOnce          sync.Once
	turnService       *sessionhost.TurnIO
	// busService owns the bus handle and watcher; busMu guards its creation.
	busMu              sync.Mutex
	busService         *bushost.Service
	shellServicesOnce  sync.Once
	foundationServices foundationStartupServices
	// personMu guards the person's chosen name, kept in the bus and read
	// from it once (person_name.go).
	personMu       sync.Mutex
	personLoaded   bool
	personChosen   string
	personIdentity atomic.Int64
	// devinPrices are Devin's model prices, read from its command line
	// (devin_prices.go).
	devinPrices devinPriceCache

	// agentLogs are the chat logs and the protocol trace (agentlogs.go).
	agentLogs agentLogs

	ledgerOnce sync.Once
	ledger     *sessionhost.SteeringLedger
	journals   sessionhost.Journal // serializes message-time persistence
	cmu        sync.Mutex          // durable visible conversation histories and links
	// runtime operations and their settings snapshots share mu.
	runtime sessionhost.Runtime
	wakeNow func() time.Time
	// connectGraceOverride replaces how long the page has to open a chat it is
	// asked to connect: a test sets a short time, or a negative one to leave
	// the chat to the page alone.
	connectGraceOverride time.Duration
	closedOnce           sync.Once
	closedService        *sessionhost.ClosedSessions
	// commands are the commands Devin last offered, its own and the skills it
	// found, for the skills menu.
	commands []Skill

	// playersValue is the window's Players (players.go), made once.
	playersOnce  sync.Once
	playersValue *windowPlayers

	busChatsOnce        sync.Once
	busChatsService     *sessionhost.BusChats
	subagentsOnce       sync.Once
	subagentsService    *sessionhost.SubagentService
	continuationOnce    sync.Once
	continuationService *sessionhost.Continuations
	captureOnce         sync.Once
	captureService      *sessionhost.TranscriptCapture
	sessionsOnce        sync.Once
	sessionsService     *sessionhost.SessionLifecycle
	optionsOnce         sync.Once
	optionsService      *sessionhost.Options
	permissionOnce      sync.Once
	permissionService   *sessionhost.Permissions
	qseq                atomic.Int64

	bridgeMu     sync.Mutex
	appletBridge *appletBridgeServer

	// relayMu guards relay, the window's host for the thin MCP helpers
	// (relay_host.go).
	relayMu sync.Mutex
	relay   *relayOwner

	// accounts are the accounts providers report, by provider
	// (provider_account.go).
	accounts map[string]ProviderAccount

	// clocks number the state events the window owns (state_versions.go).
	clocks stateClocks

	// terminals owns the running shells (terminal_shells.go).
	terminals *terminals.Service

	// update is the installed build the window watches for Restart to
	// Update (update.go); updateStop ends the watch.
	updMu sync.Mutex
	// resuming counts the background work of a restart: the wait for the chats
	// to finish (restartWhenIdle), and the telling of paused chats to carry on
	// that a cancelled restart starts (CancelRestart). A test waits for it
	// before its folder and its bus go.
	resuming sync.WaitGroup
	update   *updateWatch
	// writing is how many documents are being written to where they are
	// kept (admitWrite), guarded by updMu.
	writing    int
	updateStop chan struct{}

	hmu sync.Mutex // the history file

	appletMu            sync.Mutex
	appletHost          *host.Service
	taskServices        taskServiceState
	serviceChats        serviceChatState
	taskQuestions       taskQuestionState
	workspaceOperations workspaceOperationState
	templatePreparation templatePreparationState

	// notices are the operating system's notifications (host_notices.go).
	notices hostNotices

	// sink, when set, also receives every event; the live tests use it in
	// place of the window.
	sink func(name string, data any)
	// shows is the slide show on another display, if one is running
	// (show_sessions.go).
	shows showHost
	// events carries every event to the page (shell_server.go).
	events interface{ Emit(name string, data any) }
}

func NewApp() *App {
	if foundationProfileSelected {
		return newFoundationApp()
	}
	settings, err := loadSettings()
	if err == nil {
		var migrated Settings
		var changed bool
		migrated, changed, err = migrateWorkspaceSettings(settings)
		if err == nil && settings.registryAbsent && settings.legacyRegistry {
			backUpSettingsBeforeSplit()
		}
		if err == nil && (changed || settings.legacyRegistry) {
			// Saving writes the registry file and leaves it out of settings.json.
			err = saveSettings(migrated)
		} else if err == nil && settings.registryAbsent {
			// Nothing else to save, but the registry file is what tells the
			// command line that the registry has been moved.
			err = workspaces.Save(configDir(), migrated.WorkspaceRecords)
		}
		if err == nil {
			settings = migrated
		} else {
			err = fmt.Errorf("load workspace identities: %w", err)
		}
	}
	native, nativeErr := readNativeWindowState()
	if err == nil {
		err = nativeErr
	}
	setLogLevel(settings.LogLevel)
	openAppLog()
	acp.Logf = func(format string, args ...any) { logf("agent", "info", format, args...) }
	// The folder is there from the start, so it can be found before anything
	// is written to it. Earlier releases kept the protocol trace beside the
	// settings; that copy is out of date and goes.
	_ = os.MkdirAll(logDir(), 0o700)
	_ = os.Remove(filepath.Join(configDir(), "acp-trace.log"))
	if err != nil {
		logf("core", "error", "starting: %v", err)
	}
	a := &App{settings: settings, startupErr: err, nativeWindow: native}
	a.providerModuleTable()
	// Each trim of the chats' event logs is logged, so the bounds can be
	// checked against real use (docs/plans/event-streams.md).
	logs := sessionhost.NewChatLogs(sessionhost.DefaultChatLogLimits)
	logs.Logf = func(level, format string, args ...any) { logf("chat", level, format, args...) }
	a.runtime.SetChatLogsLocked(logs)
	a.queueStore = newQueueStore()
	a.runtime.SetQueueStore(a.queueStore)
	a.useSpeakerNames()
	return a
}

// windowStarted is when this program started, which tells the chats it has
// opened from those an earlier window left open on the bus.
var windowStarted = time.Now()

func (a *App) startup(ctx context.Context) {
	if a.foundation != nil {
		a.startFoundation(ctx)
		return
	}
	if _, err := a.fileAccessService(); err != nil {
		logf("core", "warning", "file-access policy could not be opened; provider reads will fail closed")
	}
	a.watchFileAccess(ctx)
	a.ctx = ctx
	if err := a.startDesktopProfile(ctx); err != nil {
		logf("core", "warning", "desktop profiling could not start: %v", err)
	}
	if err := a.startTaskServices(); err != nil {
		logf("core", "error", "window services could not start: %v", err)
	}
	if err := a.keepWhatsNew(); err != nil {
		logf("core", "warning", "the first-start feature card could not be kept: %v", err)
	}
	// An applet's action written outside this program asks the page
	// through the same questions this program's own applets do.
	pageask.Set(func(ctx context.Context, kind string, args any, within time.Duration) (string, error) {
		return a.askPageWithin(ctx, kind, args, within)
	})
	logf("core", "info", "%s %s started", product.Name, shownVersion())
	logRestartWait()
	// A product that renamed its programs moves an installation to the
	// current names before any chat starts (program_names.go).
	a.moveProgramsToCurrentNames()
	go a.resumePaused(true)
	a.restoreTerminalShutdownNotice()
	a.startHostNotices()
	a.hearSourceChanges()
	go a.sweepDrafts()
	go a.installStandardFiles()
	go pruneAgentLogs()
	go sweepSetAsideAtStart()
	go a.catchUpClaudeAdapter()
	_ = a.appletHostService().StartMaintenance()
	// The bus is opened here, so that the schema and upgrade checks are a
	// cost of starting and never of a call.
	if b, err := a.busHost().Bus(); err != nil {
		logf("bus", "error", "opening the bus: %v; chats will not be woken by messages", err)
	} else if n, err := b.EndWindowSessionsSeenBefore(ctx, windowStarted); err != nil {
		logf("bus", "warning", "ending the chats an earlier window left open: %v", err)
	} else if n > 0 {
		// A window that was killed, or replaced while chats were open, ended
		// none of them on the bus (docs/design/bus-open-chats.md).
		logf("bus", "info", "ended %d chats that an earlier window left open on the bus", n)
	}
	a.shortenTitles()
	if err := a.reconcileChatRemovals(); err != nil {
		logf("chat", "error", "finishing saved chat removals: %v", err)
	}
	if err := a.repinContinuedChats(); err != nil {
		logf("chat", "error", "moving chat pins to their chats' newest stages: %v", err)
	}
	if err := a.removeHiddenChats(); err != nil {
		logf("chat", "error", "moving hidden chats to the Recycle Bin: %v", err)
	}
	if err := a.retireStaleAddresses(); err != nil {
		logf("bus", "error", "retiring the addresses of chats that are gone: %v", err)
	}
	go a.watchChatCleanup(ctx)
	a.nameContinuations()
	// A chat deleted or continued while it was not running has queued messages that
	// cannot wait for it to be opened.
	go a.queueRestorer().Sweep()
	go a.detectTeams()
	a.busHost().StartWatcher(ctx)
	a.updateStop = make(chan struct{})
	go a.watchUpdates(a.updateStop)
	// Packages are looked for only where the build registered a source
	// (package_updates.go); Dinah's own build registers none.
	if len(setup.SourceIDs()) > 0 {
		go a.watchPackageUpdates(a.updateStop)
	}
	a.startStartupHistoryRelease(ctx)
}

func (a *App) shutdown(ctx context.Context) {
	if a.foundation != nil {
		a.stopFoundation(ctx)
		return
	}
	a.startupHistory.stop()
	a.closeDesktopProfile()
	if !a.closeTaskServices() && !a.closeTaskServices() {
		// Both attempts own fresh cleanup contexts. Keep the failed Window
		// and shared dependencies intact if cleanup still cannot join.
		logf("core", "error", "shared teardown remains pending after retry")
		return
	}
	a.taskServices.mu.Lock()
	hadTaskHost := a.taskServices.host != nil
	a.taskServices.mu.Unlock()
	if hadTaskHost {
		a.emit("task:host", map[string]string{"phase": "shared-teardown"})
	}
	a.drawingMu.Lock()
	pictures := a.drawingService
	a.drawingService = nil
	a.drawingMu.Unlock()
	if pictures != nil {
		pictures.Close()
	}
	a.closeShows()
	a.closeResponsiveness()
	// The watcher stops before the handle it shares is closed.
	a.busHost().StopWatcher()
	// A look at a chat whose window was closed ends a session too. None
	// begins after this, and the ones running are waited for.
	a.stopWindowCloses()
	// The watcher admits session-close and fallback provider-stop work. Join
	// its final round before waiting, so no new work can enter the wait group.
	// Keep teardown dependencies available until that tracked work finishes.
	a.closedSessions().Wait()

	a.mu.Lock()
	if a.exitTimer != nil {
		a.exitTimer.Stop()
		a.exitTimer = nil
	}
	if a.closeTimer != nil {
		a.closeTimer.Stop()
		a.closeTimer = nil
	}
	a.closeRequest = ""
	watch := a.folderWatch
	a.mu.Unlock()
	if watch != nil {
		watch.close()
	}
	a.stopSourceChanges()
	a.mu.Lock()
	extensions := a.extensions
	a.mu.Unlock()
	if extensions != nil {
		_ = extensions.Close()
	}
	a.appletMu.Lock()
	applets := a.appletHost
	a.appletMu.Unlock()
	if applets != nil {
		applets.Close()
	}
	a.turnIO().StopNativeAdmissions()
	a.lifecycle().StopAll()
	// A turn that is still ending writes its history and settings, so it is waited for before they are closed.
	a.turnIO().Close(5 * time.Second)
	// The relay serves the bus and the applet bridge, so it is joined before
	// either is closed.
	a.closeRelayHost()
	a.shutdownTerminals(a.terminalService().Shutdown)
	a.mu.Lock()
	open := make([]*Session, 0, a.runtime.ConversationCountLocked())
	for _, s := range a.runtime.ConversationsLocked() {
		open = append(open, s)
	}
	a.mu.Unlock()
	for _, s := range open {
		a.busCoordinator().LeaveBus(s)
	}
	a.closeChatStates()
	a.busHost().CloseHandle()
	a.queueStore.Close()
	a.closeJudges()
	a.closeAppletBridge()
	a.closeAgentLogs()
	a.closeFileAccess()
	a.notices.close()
	if a.updateStop != nil {
		close(a.updateStop)
	}
	// Last, once everything this window holds is let go, the new build
	// starts when the window is closing for Restart to Update.
	a.startUpdate()
}

// State is what the page needs on load.
type State struct {
	Foundation bool `json:"foundation"`

	NewWindowMode string `json:"newWindowMode"`
	// WindowModes is each kind of window's own choice (window_modes.go), and
	// WindowModesShipped the choice each ships with, which Reset returns to.
	WindowModes        map[string]string `json:"windowModes"`
	WindowModesShipped map[string]string `json:"windowModesShipped"`
	// NotifyWhenNeeded shows the operating system's notifications when an
	// agent needs the person (host_notices.go).
	NotifyWhenNeeded bool `json:"notifyWhenNeeded"`
	// PromptSendKey is "enter" or "ctrl-enter" (prompt_keys.go).
	PromptSendKey string `json:"promptSendKey"`
	// InstructionsForEveryChat is the person's standing text for every chat.
	InstructionsForEveryChat string `json:"instructionsForEveryChat"`
	// InstructionsForEveryTeamLead is the person's standing text for every team lead.
	InstructionsForEveryTeamLead string `json:"instructionsForEveryTeamLead"`
	BackgroundChatLimit          int    `json:"backgroundChatLimit"`
	// PersonName is the name the person chose, AccountName the operating
	// system's name for the account, used when none was chosen, and
	// BusHandle the person's address on the bus, which headings replace
	// with the name (person_name.go).
	PersonName  string `json:"personName"`
	AccountName string `json:"accountName"`
	BusHandle   string `json:"busHandle"`
	// DocumentViews is the view each media type opens in (document_views.go).
	DocumentViews map[string]string `json:"documentViews"`
	// OllamaApprovals is when Ollama's own tools ask the person
	// (ollama_approvals.go).
	OllamaApprovals string `json:"ollamaApprovals"`
	// OllamaFileScope and OllamaFileFolders are where Ollama's file tools
	// may go (ollama_files.go).
	OllamaFileScope   string   `json:"ollamaFileScope"`
	OllamaFileFolders []string `json:"ollamaFileFolders"`
	// OllamaRoundLimit is how many rounds of tool calls an Ollama turn may take
	// (ollama_rounds.go).
	OllamaRoundLimit OllamaRoundLimit `json:"ollamaRoundLimit"`
	OllamaContextCap int              `json:"ollamaContextCap"`
	// CodexApprovals is how far a Codex chat may go without asking
	// (codex_approvals.go).
	CodexApprovals string `json:"codexApprovals"`
	// CodexArchiveClosed says the thread of a closed Codex chat is archived
	// (agent_threads.go).
	CodexArchiveClosed bool `json:"codexArchiveClosed"`
	// FileLimits are each provider's limit on the files in one message,
	// with its documented default and source (file_limits.go).
	FileLimits map[string]ProviderFileLimit `json:"fileLimits"`
	// OptionSubstitutions are the substitutions the person stored for each
	// provider, for a chat whose saved value is not offered
	// (option_substitutions.go).
	OptionSubstitutions  map[string][]OptionSubstitution `json:"optionSubstitutions"`
	DefaultProvider      string                          `json:"defaultProvider"`
	CodexAppletApprovals string                          `json:"codexAppletApprovals"`
	Workspace            string                          `json:"workspace"`
	WorkspaceID          string                          `json:"workspaceId"`
	WorkspaceRecords     []WorkspaceRecord               `json:"workspaceRecords"`
	Workspaces           []string                        `json:"workspaces"`
	Recent               []string                        `json:"recent"`
	// MissingWorkspaces are the workspaces whose main folder is not on the
	// computer, by ID (workspace_export.go).
	MissingWorkspaces []string `json:"missingWorkspaces"`
	Approvals         string   `json:"approvals"`
	Connected         bool     `json:"connected"`

	Titles       map[string]string          `json:"titles"`
	HiddenCount  int                        `json:"hiddenCount"`
	Catalog      []acp.ConfigOption         `json:"catalog"`
	Defaults     map[string]json.RawMessage `json:"defaults"`
	Pinned       []string                   `json:"pinned"`
	ShowThinking bool                       `json:"showThinking"`
	Templates    []Template                 `json:"templates"`
	UsagePage    string                     `json:"usagePage"`
	Version      string                     `json:"version"`
	// LogLevel is how much the log keeps (applog.go).
	LogLevel string `json:"logLevel"`
	// Product is what the page shows of the product this build is
	// (product.go).
	Product ProductInfo `json:"product"`
	// PackageSources is how many package sources the build registered
	// (package_updates.go). With none, the page offers no package updates.
	PackageSources int `json:"packageSources"`
}

// State is what the page needs to draw itself. It is the page's first call
// at startup, so it does no slow work under the lock: finding Devin, which
// starts Devin to check it, is left to the calls that need Devin.
func (a *App) State() State {
	s := a.stateLocked()
	// The name is read outside the lock, since carrying it over saves the
	// settings.
	s.PersonName = a.chosenPersonName()
	// Whether a main folder is there is asked of the disk, so it is asked
	// after the lock is released.
	s.MissingWorkspaces = missingWorkspaces(s.WorkspaceRecords)
	return s
}

func (a *App) stateLocked() State {
	return a.stateSnapshot(accountName())
}

func (a *App) stateSnapshot(account string) State {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := State{Foundation: a.foundation != nil, Workspace: a.settings.Workspace, Recent: append([]string{}, a.settings.Recent...), Approvals: a.settings.Approvals,
		WorkspaceID: a.settings.WorkspaceID, WorkspaceRecords: workspaces.Copy(a.settings.WorkspaceRecords),
		NewWindowMode: a.settings.NewWindowMode, WindowModes: effectiveWindowModes(a.settings), WindowModesShipped: effectiveWindowModes(Settings{}), NotifyWhenNeeded: !a.settings.HostNotificationsOff, PromptSendKey: promptSendKey(a.settings), InstructionsForEveryChat: a.settings.InstructionsForEveryChat, InstructionsForEveryTeamLead: a.settings.InstructionsForEveryTeamLead, BackgroundChatLimit: backgroundChatLimit(a.settings),
		AccountName: account, BusHandle: bus.Human,
		DocumentViews: documentViews(a.settings), OllamaApprovals: ollamaApprovals(a.settings), OllamaFileScope: ollamaFileScope(a.settings), OllamaFileFolders: ollamaFileFolders(a.settings), OllamaRoundLimit: ollamaRoundLimit(a.settings), OllamaContextCap: ollamaContextCap(a.settings), CodexApprovals: codexApprovals(a.settings), CodexArchiveClosed: a.settings.CodexArchiveClosed,
		FileLimits: fileLimitViews(a.settings), OptionSubstitutions: optionSubstitutionViews(a.settings),
		Workspaces: append([]string{}, a.settings.Workspaces...),
		// Copies, since the state is encoded for the page after the lock is
		// released, while a chat may be renamed in the same maps.
		Titles: a.chatTitlesLocked(), HiddenCount: a.chatHiddenCountLocked(), Catalog: append([]acp.ConfigOption(nil), a.settings.Catalog...), Defaults: maps.Clone(a.settings.Defaults), Pinned: append([]string(nil), a.settings.Pinned...), ShowThinking: a.settings.ShowThinking,
		Templates: append([]Template{}, a.settings.Templates...), UsagePage: a.usagePage(), Version: shownVersion(), LogLevel: a.settings.LogLevel,
		Product: productInfo(), PackageSources: len(setup.SourceIDs())}
	if a.foundation != nil {
		s.Titles = nil
		s.HiddenCount = 0
	}
	s.DefaultProvider = defaultProviderOf(a.settings)
	s.CodexAppletApprovals = codexAppletApprovals(a.settings.CodexAppletApprovals)
	s.Connected = a.runtime.ProviderLocked(s.DefaultProvider) != nil
	if providers.For(s.DefaultProvider).OwnPreferences {
		s.Catalog = a.settings.ProviderCatalogs[s.DefaultProvider]
		s.Defaults = a.settings.ProviderDefaults[s.DefaultProvider]
		s.Pinned = a.settings.ProviderPinned[s.DefaultProvider]
	}
	return s
}

// ChooseWorkspace asks for a folder and, when one is chosen, selects the
// workspace whose main folder it is, making one when there is none. The
// main folder is where the workspace's agents start and its flows, skills
// and document types are kept. Sessions in other workspaces go on; the page
// shows the sessions of the workspace in front.
func (a *App) ChooseWorkspace() (State, error) {
	dir, err := wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{Title: "Choose the Workspace's Main Folder", DefaultDirectory: a.currentWorkspace()})
	if err != nil || dir == "" {
		return a.State(), err
	}
	return a.SetWorkspace(dir)
}

// ForgetWorkspace takes a folder off the recent list.
func (a *App) ForgetWorkspace(dir string) (State, error) {
	if a.startupErr != nil {
		return a.State(), a.startupErr
	}
	err := a.updateSettings(func(s *Settings) error {
		var out []string
		for _, r := range s.Recent {
			if !layout.SamePath(r, dir) {
				out = append(out, r)
			}
		}
		s.Recent = out
		return nil
	})
	return a.State(), err
}

// SetApprovals sets which of the agent's actions are put to the person
// first. It takes effect when Devin next starts.
func (a *App) SetApprovals(level string) error {
	switch level {
	case ApprovalsAsk, ApprovalsDinah, ApprovalsDevin, ApprovalsAll:
	default:
		return fmt.Errorf("unknown approval level %q", level)
	}
	return a.updateSettings(func(s *Settings) error {
		s.Approvals = level
		return nil
	})
}

func (a *App) emit(name string, data any) {
	if name == "bus:changed" {
		// Person names can be written directly by another bus connection.
		// Invalidate before consumers reread the pushed identity revision.
		change, scoped := data.(bus.ViewChangeSet)
		if !scoped || change.Identity != 0 && a.personIdentity.Swap(change.Identity) != change.Identity {
			a.personMu.Lock()
			a.personLoaded = false
			a.personMu.Unlock()
		}
	}
	r := a.responsiveness.Load()
	token := r.Begin(name, responsiveness.App)
	if token.Active() {
		defer r.End(token, 0, 0, 0)
	}
	// What a team's strip shows changes with its chats' state, so any event of a chat or a notification
	// says it may have; the strips are rebuilt a moment later and sent only when they differ.
	if strings.HasPrefix(name, "agent:") || name == "notifications:added" {
		a.teamsChanged()
		a.chatStatesChanged()
	}
	if a.sink != nil {
		a.sink(name, data)
	}
	if a.events != nil {
		a.events.Emit(name, data)
	}
}

// Connect starts the Devin process, if it is not running. It opens no
// session.
func (a *App) Connect() error {
	_, _, err := a.lifecycle().Live(a.defaultProvider())
	return err
}

// Stop ends the Devin process and with it every session in it. The
// sessions stay in Devin's history and can be opened again.
func (a *App) Stop() {
	a.AgentStop(a.defaultProvider())
}

// Restart stops Devin and starts it again, so that it reads its skills, its
// configuration and its MCP servers afresh, as a skill asks after installing
// or updating them. The sessions end with the old process; the page opens the
// one in front again, which replays its history.
func (a *App) Restart() error {
	a.Stop()
	return a.Connect()
}

// Answer settles a question the agent asked, with the option the person chose.
func (a *App) Answer(key, optionID string) error {
	if strings.HasPrefix(key, "task-q-") {
		a.taskQuestions.mu.Lock()
		questions := a.taskQuestions.questions
		a.taskQuestions.mu.Unlock()
		if questions == nil {
			return taskRefusal("stale", "the task question is no longer pending")
		}
		return questions.Answer(key, optionID)
	}
	if a.permissions().Answer(key, optionID) {
		a.answerAttention(key)
	}
	return nil
}

// PendingPermissions is the permission questions waiting for the person,
// each as the agent:permission event carried it. A page that missed the
// event reads them here.
func (a *App) PendingPermissions() []map[string]any { return a.permissions().Pending() }

func (a *App) permissions() *sessionhost.Permissions {
	a.permissionOnce.Do(func() {
		a.permissionService = sessionhost.NewPermissions(sessionhost.PermissionHost{
			NextKey: func() string { return fmt.Sprintf("q%d", a.qseq.Add(1)) },
			Emit:    a.emit, NoticeQuestion: a.keepQuestion,
		})
	})
	return a.permissionService
}

// ReadFile returns a workspace file's text, for the page to show.
func (a *App) ReadFile(relPath string) (string, error) {
	a.mu.Lock()
	ws := a.settings.Workspace
	a.mu.Unlock()
	p := filepath.Join(ws, filepath.FromSlash(relPath))
	if !layout.Inside(ws, p) {
		return "", errors.New("that file is outside the workspace")
	}
	b, err := os.ReadFile(p)
	return string(b), err
}
