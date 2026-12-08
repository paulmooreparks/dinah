// Command dinah-desktop is Dinah's window: a Wails window over a PUDL page,
// with agents behind it reached through the Agent Client Protocol.
//
// Build it with `dinah install` from the top of the repository, or
//
//	go build -tags desktop,production -ldflags "-H windowsgui -s -w" ./cmd/dinah-desktop
//
// On Windows the build links the window's icon, manifest and version
// information from the rsrc_windows_*.syso files in this folder, which go
// build picks up by itself. They are made from build/windows by the
// generate directive below; run `go generate ./cmd/dinah-desktop` after
// changing anything there.
package main

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in build/windows/winres.json --out rsrc --arch amd64,arm64

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"flag"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	wails "github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"studio/internal/helpercompat"
	"studio/internal/places"
	"studio/internal/programs"
	"studio/internal/pty"

	// The product registers what it brings, when this build is another product.
	_ "studio/cmd/dinah-desktop/product"
)

// appVersion is the release the app belongs to, the same as the command's
// version, stamped by the build with -ldflags "-X main.appVersion=...".
var appVersion = "0.0.0-dev"

// shownVersion is the version the About box shows: appVersion and the commit
// the build was made from, which Go records in a program built from a
// checkout (go help build, under -buildvcs), so two builds of one version
// can be told apart.
func shownVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return appVersion
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 7 {
			return appVersion + " (" + s.Value[:7] + ")"
		}
	}
	return appVersion
}

//go:embed frontend/*.html frontend/*.css frontend/*.js frontend/*.svg frontend/pudl frontend/vendor frontend/yavc
var assets embed.FS

// webviewDataPath is the main window's browser profile, which does not
// change with the release (webview_profile.go).
func webviewDataPath() string { return webviewProfile(webviewRoot(), profileMain, appVersion) }

func main() {
	mainBegan := time.Now()
	// A product's own packages read the release from here (internal/programs).
	programs.SetRelease(appVersion)
	// --version prints the program's name and release and ends, so that
	// whoever is about to install this file can check what it is. A window
	// program has no console of its own; the caller reads the line through
	// the standard output it gave the program.
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(product.WindowProgram, appVersion)
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "--applet-mcp" {
		flags := flag.NewFlagSet("applet-mcp", flag.ExitOnError)
		stateDir := flags.String("state-dir", "", product.Name+" state directory")
		_ = flags.Parse(os.Args[2:])
		if flags.NArg() != 0 {
			log.Print("unexpected applet helper arguments")
			os.Exit(1)
		}
		if *stateDir == "" {
			if err := initializeStateDirectory(programs.StartHelper); err != nil {
				log.Print(err)
				os.Exit(1)
			}
			*stateDir = configDir()
		}
		if err := runAppletMCP(*stateDir); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "--bus-mcp" {
		if err := runBusMCP(os.Args[2:]); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	// A slide show's window is a second copy of this program (show_window.go).
	if len(os.Args) >= 2 && os.Args[1] == showOption {
		os.Exit(runSlideShow())
	}
	// A stand-alone application's window, and the service its windows
	// share, are further copies of this program (document_apps.go). Under
	// an application's own installed name the program is that application,
	// and what follows is the file to open.
	if application, ok := documentProgramApplication(os.Args[0]); ok && (len(os.Args) < 2 || !strings.HasPrefix(os.Args[1], "--")) {
		os.Exit(runDocumentWindow(append([]string{application}, os.Args[1:]...)))
	}
	if len(os.Args) >= 2 && os.Args[1] == documentOption {
		os.Exit(runDocumentWindow(os.Args[2:]))
	}
	// The last step of an installation (install_step.go).
	if len(os.Args) == 2 && os.Args[1] == installOption {
		os.Exit(runInstall())
	}
	if len(os.Args) == 2 && (os.Args[1] == documentInstallOption || os.Args[1] == documentUninstallOption) {
		os.Exit(runDocumentInstall(os.Args[1] == documentUninstallOption))
	}
	if len(os.Args) >= 2 && os.Args[1] == documentServiceOption {
		os.Exit(runDocumentService(os.Args[2:]))
	}
	// The command line's workspace export with chats (workspace_export_option.go).
	if len(os.Args) >= 2 && os.Args[1] == workspaceExportOption {
		os.Exit(runWorkspaceExport(os.Args[2:]))
	}
	// An option a product's packages added runs in place of the window.
	if len(os.Args) >= 2 {
		if run, ok := programs.StartOption(os.Args[1]); ok {
			os.Exit(run(os.Args[2:]))
		}
	}
	// A new build started by Restart to Update waits for the old window to
	// end, which lets go of the single-instance lock (update.go).
	os.Args = afterProcessEnds(os.Args)
	// Whoever starts the program with an option expects what the option
	// does, and a window in its place would only surprise them.
	if option, unknown := unknownOption(os.Args); unknown {
		fmt.Fprintln(os.Stderr, product.WindowProgram, "does not know the option", option)
		os.Exit(2)
	}
	if err := initializeStateDirectory(programs.StartWindow); err != nil {
		showStartupFailure(err)
		return
	}
	markerAccepted := time.Now()
	openAppLog()
	defer closeAppLog()
	// A window started for a test says which folder it is kept in, so that a
	// person who set the variable by mistake sees why it refuses their own.
	if root, ok := places.TestRoot(); ok {
		logf("core", "info", "the test root is %s; folders outside it are refused", root)
	}
	progress := &nativeStartupProbe{began: mainBegan, phaseLogs: true, phases: map[string]float64{}, calls: map[string]nativeStartupCall{}}
	progress.markAt("mainEntered", mainBegan)
	progress.markAt("markerAccepted", markerAccepted)
	startStartupWatchdog(progress)
	defer progress.close()
	// The Terminal's shells take the pseudoconsole's buffers as their
	// standard handles only if this process has none of its own to pass on.
	if err := pty.ReleaseStandardHandles(); err != nil {
		log.Print(err)
	}
	crashed := captureCrashes()
	progress.mark("appConstructionStarted")
	app := NewApp()
	app.startupProgress = progress
	progress.mark("appConstructed")
	appConstructed := time.Now()
	if app.startupErr != nil {
		showStartupFailure(app.startupErr)
		return
	}
	app.reportPreviousCrash(crashed)
	progress.mark("previousCrashReported")
	// The page's files, with a product's own over Dinah's (product_assets.go).
	frontend, err := productFrontend()
	progress.mark("frontendPrepared")
	if err != nil {
		log.Fatal(err)
	}
	if data, ok := productThemeData(); ok {
		themeBuiltinsSource = data
	}
	progress.mark("themePrepared")
	// A browser test drives the live page by signing in with a code the
	// window writes to this file. Whoever can set the window's environment
	// already controls it, so the hook grants nothing new. Under test the
	// window stays hidden and serves on a free port, so it never appears on
	// the person's screen or meets a Dinah they are using.
	entryFile := os.Getenv(product.ShellEntryVar())
	testing := entryFile != ""
	app.nativeStartup, err = prepareNativeStartupProbe(entryFile, mainBegan, markerAccepted, appConstructed)
	progress.mark("probePrepared")
	if err != nil {
		showStartupFailure(err)
		return
	}
	if app.nativeStartup != nil {
		progress.mu.Lock()
		progress.path = app.nativeStartup.path
		progress.serviceTimings = app.nativeStartup.serviceTimings
		progress.mu.Unlock()
		app.nativeStartup = progress
	}
	addr := shellStartupAddress(testing)
	// The page's port is taken in OnStartup, which runs only in the window
	// that holds the single-instance lock: a second launch brings the first
	// window forward and ends before it would meet the first one's port
	// (27 October 2026). OnStartup runs alongside the loading of the
	// toolkit's own page, so that page's handler waits for the outcome.
	var shell *shellServer
	var failure error
	served := make(chan struct{})
	// The window binds nothing: the page reaches the App through the shell
	// server's bridge (shell_server.go). The toolkit's own page only signs
	// the window in and sends it there.
	// A window closed maximised starts maximised through Wails' own start
	// state. Maximising it later, once the page is up, left Windows showing
	// it as maximised at its normal size (23 October 2026).
	startState := options.Normal
	if app.nativeWindow.Maximized && !testing {
		startState = options.Maximised
	}
	progress.mark("nativeHostRunRequested")
	err = wails.Run(&options.App{
		// Paul ruled on 24 November 2026 that no browser control ever
		// appears, the web view's own right-click menu included. PUDL 0.109.0
		// and yavc.app v0.2.117 now give every field, editor and selection
		// the edit menu (docs/design/chat-clipboard.md), so the web view's
		// menu is turned off.
		EnableDefaultContextMenu: false,
		Title:                    product.Name,
		Width:                    max(app.nativeWindow.Width, 720),
		Height:                   max(app.nativeWindow.Height, 480),
		MinWidth:                 720,
		MinHeight:                480,
		WindowStartState:         startState,
		StartHidden:              testing,
		AssetServer: &assetserver.Options{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				<-served
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				title := html.EscapeString(product.Name)
				progress.mark("nativeBootstrapRequested")
				// Under test the browser that signed in with the entry
				// file is the page; a second page in the hidden window
				// would answer the engine's questions to the page too, so
				// an agent's action would run twice (9 November 2026).
				if failure != nil || testing && app.nativeStartup == nil {
					fmt.Fprintf(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>%s</title></head><body></body></html>`, title)
					return
				}
				fmt.Fprintf(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>%s</title>`+
					`<meta http-equiv="refresh" content="0; url=%s"></head><body></body></html>`, title, html.EscapeString(shell.entry()))
			}),
		},
		OnStartup: func(ctx context.Context) {
			progress.mark("nativeHostStartupEntered")
			app.ctx = ctx
			progress.mark("shellServerStarted")
			shell, failure = newShellServer(app, frontend, addr)
			progress.mark("shellServerCompleted")
			close(served)
			if failure != nil {
				wruntime.Quit(ctx)
				return
			}
			go shell.serve()
			// Child agents and their installed helpers inherit only this
			// read-only endpoint, with no cookie or bearer credential.
			os.Setenv(helpercompat.EndpointEnv(), "http://"+shell.addr+helpercompat.EndpointPath)
			progress.mark("shellListening")
			if app.nativeStartup != nil {
				app.nativeStartup.mark("shellListening")
				if err := app.nativeStartup.write(); err != nil {
					log.Print(err)
				}
			} else if testing {
				os.WriteFile(entryFile, []byte(shell.entry()), 0o600)
			}
			app.startup(ctx)
			progress.mark("appStartupCompleted")
		},
		OnDomReady: func(ctx context.Context) {
			progress.mark("nativeDOMEvent")
			app.restoreNativeWindow(ctx)
		},
		// A window whose page could not be served closes without asking the
		// page, which never loaded, and has nothing of the App's to shut down.
		OnBeforeClose: func(ctx context.Context) bool {
			<-served
			if failure != nil {
				return false
			}
			return app.beforeClose(ctx)
		},
		OnShutdown: func(ctx context.Context) {
			<-served
			if failure == nil {
				app.shutdown(ctx)
			}
		},
		BackgroundColour: &options.RGBA{R: 255, G: 255, B: 255, A: 1},
		// A second launch brings this window forward rather than starting a
		// second App, which would keep its own settings in memory and save
		// over the first's.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: instanceID(),
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				// A window under test stays hidden.
				if app.ctx != nil && !testing {
					wruntime.WindowUnminimise(app.ctx)
					wruntime.Show(app.ctx)
				}
			},
		},
		Windows: &windows.Options{WebviewUserDataPath: webviewDataPath(), WindowClassName: windowClass},
	})
	if shell != nil {
		shell.close()
	}
	if err != nil {
		log.Fatal(err)
	}
	if failure != nil {
		showStartupFailure(failure)
	}
}

// instanceID is the single-instance lock's name. The lock keeps one window
// per state folder, since it exists so that a second window cannot save
// over the first's settings. The account's own state folder keeps the name
// it has always had, so an old and a new window share it across an update,
// and every other state folder, such as one under test, gets a name of its
// own for that folder, the same name an older window gave it.
//
// The account's own folder is the one the system keeps for the account
// (places.AccountHome), not the one HOME or USERPROFILE give: a test that
// moves those variables writes to a state folder of its own and must not meet
// the person's window (6 December 2026). The home variable may say the
// account's own folder, as it does for every program an agent starts from the
// window (devinEnvironment); that is the same folder and so the same lock.
func instanceID() string {
	base := product.InstanceLock
	home, err := places.StateHome(product)
	if err != nil {
		// No state folder can be worked out, so no window can be sharing
		// one; the name is kept apart from the account's.
		return base + "-unresolved"
	}
	folder := strings.ToLower(filepath.Clean(home))
	if own, err := accountHome(); err == nil && own != "" && folder == strings.ToLower(filepath.Join(own, product.HomeFolder)) {
		return base
	}
	sum := sha256.Sum256([]byte(folder))
	return base + "-" + hex.EncodeToString(sum[:6])
}

// accountHome is places.AccountHome; a test replaces it.
var accountHome = places.AccountHome

// unknownOption reports the first of the window program's arguments when it
// is an option. The program's own options and a product's have been handled
// by the time this is asked, so an option still there is one nobody knows.
func unknownOption(args []string) (string, bool) {
	if len(args) >= 2 && strings.HasPrefix(args[1], "-") {
		return args[1], true
	}
	return "", false
}

// A settings failure must be visible in a Windows GUI build, which has no
// console. This window binds no application methods and cannot reset data.
func showStartupFailure(failure error) {
	log.Print(failure)
	// A rejected profile must remain untouched, including its log directory.
	if foundationProfileSelected {
		logf("core", "error", "%s could not start: %v", product.Name, failure)
	}
	title := product.Name + " Could Not Start"
	page := startupFailurePage(title, failure)
	// A window under test shows nothing on the person's screen. It builds the
	// page all the same, so a product that keeps its words for the failure in
	// its own log (programs.RegisterStartupFailureText) writes them for the
	// test to read.
	if os.Getenv(product.ShellEntryVar()) != "" {
		return
	}
	err := wails.Run(&options.App{Title: title, Width: 800, Height: 420,
		AssetServer: &assetserver.Options{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(page))
		})}})
	if err != nil {
		log.Print(err)
	}
}

// startupFailurePage is the page that says the window could not start. A
// product's own words for the failure (programs.RegisterStartupFailureText)
// replace the general words and the error.
func startupFailurePage(title string, failure error) string {
	head := "<!doctype html><html><head><title>" + html.EscapeString(title) + "</title></head><body style='font:16px system-ui;padding:24px'><h1>" + html.EscapeString(title) + "</h1>"
	if text, ok := programs.StartupFailureText(failure); ok {
		var body strings.Builder
		for _, paragraph := range strings.Split(text, "\n\n") {
			body.WriteString("<p>" + html.EscapeString(paragraph) + "</p>")
		}
		return head + body.String() + "</body></html>"
	}
	return head + "<p>The reason is below. Resolve it, then open " + html.EscapeString(product.Name) + " again. Your files have not been reset.</p><pre style='white-space:pre-wrap'>" + html.EscapeString(failure.Error()) + "</pre></body></html>"
}
