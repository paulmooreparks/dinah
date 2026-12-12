package main

import (
	"context"
	"encoding/json"
	"errors"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"studio/internal/agents"
	"studio/internal/foundation"
	"studio/internal/pageask"
	"studio/internal/providers"
	"studio/internal/sessionhost"
	"studio/internal/workspaces"
)

func newFoundationApp() *App {
	settings := Settings{Approvals: ApprovalsDevin, NewWindowMode: "floating"}
	data, err := os.ReadFile(filepath.Join(configDir(), "settings.json"))
	if err == nil {
		err = json.Unmarshal(data, &settings)
	} else if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	records, e := workspaces.Load(configDir())
	if e == nil {
		settings.WorkspaceRecords = records
	} else if !errors.Is(e, workspaces.ErrNoRegistry) {
		err = errors.Join(err, e)
	}
	s, e := foundation.Open(context.Background(), configDir())
	err = errors.Join(err, e)
	native, nativeErr := readNativeWindowState()
	err = errors.Join(err, nativeErr)
	a := &App{settings: settings, startupErr: err, foundation: s, nativeWindow: native}
	a.providerModuleTable()
	limits := sessionhost.DefaultChatLogLimits
	limits.Bytes = 4 << 20
	limits.TotalBytes = 16 << 20
	a.runtime.SetChatLogsLocked(sessionhost.NewChatLogs(limits))
	a.queueStore = newQueueStore()
	a.runtime.SetQueueStore(a.queueStore)
	return a
}
func (a *App) startFoundation(ctx context.Context) {
	if a.ctx == nil {
		a.ctx = ctx
	}
	pageask.Set(func(ctx context.Context, kind string, args any, within time.Duration) (string, error) {
		return a.askPageWithin(ctx, kind, args, within)
	})
}

func (a *App) startFoundationServices(ctx context.Context) {
	finish := a.timeFoundationService("FileAccess")
	if _, err := a.fileAccessService(); err != nil {
		logf("core", "warning", "file-access policy could not be opened; provider reads will fail closed")
	}
	a.watchFileAccess(ctx)
	finish()
	finish = a.timeFoundationService("DesktopProfile")
	if err := a.startDesktopProfile(ctx); err != nil {
		logf("core", "warning", "desktop profiling could not start: %v", err)
	}
	finish()
	finish = a.timeFoundationService("TaskServices")
	if err := a.startTaskServices(); err != nil {
		logf("core", "error", "window services could not start: %v", err)
	}
	finish()
	finish = a.timeFoundationService("StorageServicesLaunch")
	if stop, err := a.startFoundationStorageServices(ctx); err != nil {
		logf("core", "error", "foundation storage services could not start: %v", err)
	} else {
		a.foundationServices.keep(stop)
	}
	finish()
	a.startFoundationSharedServices()
	// No legacy catalog, replay reconstruction, continuation or migration sweep.
	finish = a.timeFoundationService("BusOpen")
	if b, err := a.busHost().Bus(); err != nil {
		logf("bus", "error", "opening the bus: %v", err)
	} else {
		finish()
		finish = a.timeFoundationService("BusPriorWindowReconcile")
		if _, err := b.EndWindowSessionsSeenBefore(ctx, windowStarted); err != nil {
			logf("bus", "warning", "ending the chats an earlier window left open: %v", err)
		}
		finish()
		a.runFoundationService("TeamDetection", a.detectTeams)
		finish = a.timeFoundationService("BusWatcherLaunch")
		a.busHost().StartWatcher(ctx)
		a.foundationServices.keep(a.busHost().StopWatcher)
	}
	finish()
	finish = a.timeFoundationService("UpdateWatchersLaunch")
	a.startFoundationUpdateWatchers()
	finish()
	a.startupProbe().mark("deferredServicesCompleted")
	if a.nativeStartup != nil {
		if err := a.nativeStartup.write(); err != nil {
			logf("core", "warning", "native startup receipt could not be updated: %v", err)
		}
	}
}
func (a *App) stopFoundation(ctx context.Context) {
	a.stopScopedLeadRetries()
	a.turnIO().StopNativeAdmissions()
	a.lifecycle().StopAll()
	if !a.turnIO().Close(5 * time.Second) {
		return
	}
	a.scopedLeadCopies.Clear()
	a.foundationServices.close()
	if !a.closeTaskServices() && !a.closeTaskServices() {
		return
	}
	a.closeDesktopProfile()
	a.closeRelayHost()
	a.busHost().StopWatcher()
	a.busHost().CloseHandle()
	a.queueStore.Close()
	a.shutdownTerminals(a.terminalService().Shutdown)
	a.closeJudges()
	a.closeAppletBridge()
	a.closeAgentLogs()
	a.closeFileAccess()
	a.notices.close()
	a.foundation.Close()
	a.startUpdate()
}

func (a *App) foundationNewIdentity(in sessionhost.Identity, chatID string) (sessionhost.Identity, error) {
	if a.foundation == nil {
		return in, nil
	}
	ctx := context.Background()
	c, err := a.foundation.CreateChat(ctx, foundation.Chat{ID: chatID, Workspace: in.Cwd, Title: in.Title})
	if err != nil {
		return in, err
	}
	p := foundation.ProviderSession{ID: foundation.NewID(), ChatID: c.ID, Provider: in.Provider, NativeID: in.ID}
	if err = a.foundation.AttachSession(ctx, p); err != nil {
		return in, err
	}
	in.NativeID = in.ID
	in.ID = c.ID
	in.ProviderSessionID = p.ID
	return in, nil
}
func (a *App) foundationSavedIdentity(in sessionhost.Identity) (sessionhost.Identity, error) {
	if a.foundation == nil {
		return in, nil
	}
	c, err := a.foundation.Chat(context.Background(), in.ID)
	if err != nil {
		return in, err
	}
	p, err := a.foundation.Session(context.Background(), c.ActiveSessionID)
	if err != nil {
		return in, err
	}
	in.NativeID = p.NativeID
	in.ProviderSessionID = p.ID
	in.Provider = p.Provider
	in.Cwd = c.Workspace
	in.Title = c.Title
	return in, nil
}
func (a *App) nativeSessionAddress(id string) string {
	if a.foundation == nil {
		return id
	}
	if s := a.session(id); s != nil {
		return s.NativeID()
	}
	in, err := a.foundationSavedIdentity(sessionhost.Identity{ID: id})
	if err != nil {
		return ""
	}
	return in.NativeID
}

// Only a live attachment owned by this exact provider connection can translate
// a native event into a stable chat. Unknown and cross-session events refuse.
func (a *App) foundationIncoming(conn sessionhost.Connection, native string) (string, bool) {
	if a.foundation == nil {
		return native, true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.runtime.ConversationsLocked() {
		if s.Open() && s.NativeID() == native && a.foundationConnectionLocked(s) == conn {
			return s.ID(), true
		}
	}
	return "", false
}
func (a *App) FoundationChat(id string) (foundation.Chat, error) {
	if a.foundation == nil {
		return foundation.Chat{}, foundation.ErrProfileFormat
	}
	c, err := a.foundation.Chat(context.Background(), id)
	if err != nil {
		return c, err
	}
	p, err := a.foundation.Session(context.Background(), c.ActiveSessionID)
	c.Provider = p.Provider
	c.Model = p.Model
	return c, err
}
func (a *App) FoundationChats(after string) ([]foundation.Chat, error) {
	if a.foundation == nil {
		return nil, foundation.ErrProfileFormat
	}
	return a.foundation.ListChats(context.Background(), after, 100)
}

func (a *App) ReadChatDisplayPrompts(id, cursor string, newer bool) ([]foundationProjectedPrompt, error) {
	return a.foundationProjectedPrompts(id, cursor, newer)
}
func (a *App) foundationSessionList(ws string) ([]SessionInfo, error) {
	page, err := a.foundation.ReadDirectory(context.Background(), foundation.DirectoryQuery{Workspace: ws})
	if err != nil {
		return nil, err
	}
	out := []SessionInfo{}
	for _, c := range page.Chats {
		info := SessionInfo{ID: c.ID, Cwd: c.Workspace, Title: c.Title, Provider: c.Provider, Model: a.foundationModelName(c.Provider, c.Model), UpdatedAt: c.UpdatedAt}
		if live := a.session(c.ID); live != nil {
			info = live.InfoVersioned()
		}
		out = append(out, info)
	}
	return out, nil
}
func (a *App) foundationSavedChats() (SavedChatInventory, error) {
	return a.ReadChatDirectory(foundation.DirectoryQuery{})
}

func (a *App) ReadChatDirectory(q foundation.DirectoryQuery) (SavedChatInventory, error) {
	if a.foundation == nil {
		return SavedChatInventory{}, foundation.ErrProfileFormat
	}
	page, err := a.foundation.ReadDirectory(context.Background(), q)
	out := SavedChatInventory{Generation: "foundation-2", Chats: []SavedChatInfo{}, After: page.After, HasMore: page.HasMore}
	models := map[string]string{}
	for _, c := range page.Chats {
		key := c.Provider + "\x00" + c.Model
		model, ok := models[key]
		if !ok {
			model = a.foundationModelName(c.Provider, c.Model)
			models[key] = model
		}
		// A chat with no session in this run is closed. The engine says so, because a
		// row without a state is drawn as Unknown (docs/plans/chat-states.md).
		info := SessionInfo{ID: c.ID, Cwd: c.Workspace, Title: c.Title, Provider: c.Provider, Model: model, UpdatedAt: c.UpdatedAt, State: &ChatState{Life: lifeClosed}}
		if live := a.session(c.ID); live != nil {
			info = live.InfoVersioned()
			info.UpdatedAt = sessionhost.LatestActivity(info.UpdatedAt, c.UpdatedAt)
		}
		out.Chats = append(out.Chats, SavedChatInfo{SessionInfo: info, ChatID: info.ID, Resolution: "ready", ObservationSource: "foundation", Freshness: "current"})
	}
	return out, err
}

func (a *App) foundationModelName(provider, model string) string {
	a.mu.Lock()
	catalog := a.settings.ProviderCatalogs[provider]
	if !providers.For(provider).OwnPreferences {
		catalog = a.settings.Catalog
	}
	a.mu.Unlock()
	value, _ := json.Marshal(model)
	if name := agents.ModelValueName(catalog, value); name != "" {
		return name
	}
	return model
}

type foundationTextSource struct {
	Token  string `json:"token"`
	Offset string `json:"offset"`
	Bytes  string `json:"bytes"`
}

// foundationImage is a saved picture. Its address carries the history's
// fence, which moves on as the chat adds rows; its key says which picture it
// is (source chat, sequence and content hash) whatever the fence, so the page
// can keep a picture it has already drawn.
type foundationImage struct {
	URL      string `json:"url"`
	Key      string `json:"key,omitempty"`
	MimeType string `json:"mimeType"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
}
type foundationDisplayMessage struct {
	TurnID            string                        `json:"turnId,omitempty"`
	ItemID            string                        `json:"itemId,omitempty"`
	ContentMode       string                        `json:"contentMode,omitempty"`
	SteerID           string                        `json:"steerId,omitempty"`
	SteerState        string                        `json:"steerState,omitempty"`
	ProviderSessionID string                        `json:"providerSessionId,omitempty"`
	HostTurn          string                        `json:"hostTurn,omitempty"`
	ToolCallID        string                        `json:"toolCallId,omitempty"`
	ToolTitle         string                        `json:"toolTitle,omitempty"`
	ToolStatus        string                        `json:"toolStatus,omitempty"`
	IsolatedItem      bool                          `json:"isolatedItem,omitempty"`
	ToolOutput        bool                          `json:"toolOutput,omitempty"`
	ToolCommand       string                        `json:"toolCommand,omitempty"`
	Delivered         *sessionhost.DeliveredMessage `json:"delivered,omitempty"`
	Kind              string                        `json:"kind,omitempty"`
	Time              string                        `json:"time,omitempty"`
	Seq               string                        `json:"seq"`
	PicturePart       bool                          `json:"picturePart,omitempty"`
	Foundation        bool                          `json:"foundation"`
	Images            []foundationImage             `json:"images,omitempty"`
	Role              string                        `json:"role"`
	Text              string                        `json:"text"`
	Provider          string                        `json:"provider"`
	SessionID         string                        `json:"sessionId"`
	MessageComplete   bool                          `json:"messageComplete"`
	TextSource        *foundationTextSource         `json:"textSource,omitempty"`
}
type foundationDisplay struct {
	Work               *sessionhost.FoundationWork `json:"work,omitempty"`
	StreamGen          string                      `json:"streamGen,omitempty"`
	StreamThrough      uint64                      `json:"streamThrough"`
	Available          bool                        `json:"available"`
	Complete           bool                        `json:"complete"`
	Recoverable        bool                        `json:"recoverable"`
	Messages           []foundationDisplayMessage  `json:"messages"`
	HasBefore          bool                        `json:"hasBefore"`
	Before             string                      `json:"before"`
	Warning            string                      `json:"warning,omitempty"`
	Backfilling        bool                        `json:"backfilling"`
	HistoryUnavailable bool                        `json:"historyUnavailable,omitempty"`
	Local              bool                        `json:"local"`
}

type foundationTextRequest struct {
	ChatID string `json:"chatId"`
	Source string `json:"source"`
	Offset string `json:"offset"`
}

func (a *App) ReadChatDisplayText(q foundationTextRequest) (foundation.TextRange, error) {
	if a.foundation == nil {
		return foundation.TextRange{}, foundation.ErrProfileFormat
	}
	return a.readFoundationProjectedText(q)
}

func (a *App) foundationPicture(w http.ResponseWriter, r *http.Request) {
	if a.foundation == nil {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	seq, err := strconv.ParseInt(q.Get("seq"), 10, 64)
	if err != nil || seq <= 0 {
		http.NotFound(w, r)
		return
	}
	fence, fenceErr := strconv.ParseInt(q.Get("fence"), 10, 64)
	if fenceErr != nil || fence <= 0 {
		http.NotFound(w, r)
		return
	}
	file, err := a.foundation.OpenHistoryPictureAtFence(r.Context(), q.Get("chat"), foundation.MessageKey{ChatID: q.Get("source"), Seq: seq}, fence, q.Get("hash"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, q.Get("hash"), info.ModTime(), file)
}

func (a *App) SaveChatHistory(id string) (string, error) {
	if a.foundation == nil {
		return "", foundation.ErrProfileFormat
	}
	c, err := a.foundation.Chat(context.Background(), id)
	if err != nil {
		return "", err
	}
	path, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{Title: "Save the run", DefaultDirectory: c.Workspace, DefaultFilename: product.ID + "-run-" + time.Now().Format("2006-01-02-1504") + ".md", Filters: []wruntime.FileFilter{{DisplayName: "Markdown (*.md)", Pattern: "*.md"}}})
	if err != nil || path == "" {
		return "", err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".history-export-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	err = a.writeFoundationMarkdown(context.Background(), c, file)
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil {
		return "", err
	}
	if err = os.Rename(file.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

func (a *App) writeFoundationMarkdown(ctx context.Context, chat foundation.Chat, w io.Writer) error {
	return a.writeFoundationMarkdownThrough(ctx, chat, 0, w)
}

// A positive sequence fence excludes messages appended after switch preparation.
func (a *App) writeFoundationMarkdownThrough(ctx context.Context, chat foundation.Chat, through int64, w io.Writer) error {
	return a.writeFoundationInheritedMarkdownThrough(ctx, chat, through, w)
}
