// Command dinah is Dinah's command line: the message bus's tools for the
// agents, the launchers for terminal agents, and the page server.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	buildpolicy "studio"
	"studio/internal/bus"
	"studio/internal/helpercompat"
	"studio/internal/hooks"
	"studio/internal/mcpserver"
	"studio/internal/places"
	"studio/internal/profile"
	"studio/internal/programs"
	"studio/internal/server"
	"studio/internal/web"
)

// product is the profile this build was made with (internal/profile), which
// gives the command's name, the product's name and the home folder.
var product = profile.Current()

// usage is the command's help. The command lines are written for a command
// name as long as "dinah"; another profile's longer name moves the
// descriptions to the right of where the columns line up.
var usage = strings.NewReplacer(
	"{cmd}", product.CommandProgram,
	"{name}", product.Name,
	"{window}", product.WindowProgram,
	"{homevar}", product.HomeVar(),
	"{home}", product.HomeFolder,
).Replace(`{cmd} is {name}'s message bus.

  {cmd} install        copy this binary to the one place Claude Code runs it
                       from (use "go run ./cmd/dinah install")
  {cmd} foundation-upgrade --profile ABSOLUTE-PATH --confirmed-offline
                       upgrade local metadata after all profile writers close
  {cmd} setup          print what to add to Claude Code to join the bus
  {cmd} serve          serve {name} and open it in the browser ({window}
                       is the {name} window, which serves it itself)
  {cmd} open           sign a browser in to a page that is already served
  {cmd} browser-sessions settings [--idle-days N] [--absolute-days N]
                       show or change browser sign-in lifetime settings
  {cmd} browser-sessions sign-out-everywhere
                       revoke all browser sign-ins and unused sign-in links
  {cmd} send TO TEXT   send a message as paul
  {cmd} claude [ARGS]  start Claude Code here, live on the bus: it wakes
                       when a message arrives (ARGS go to claude)
  {cmd} codex [ARGS]   start Codex here on the bus: it reads its messages
                       when it next takes a turn (ARGS go to codex)
  {cmd} mcp            the MCP server Claude Code starts for each session
  {cmd} hook           {name}'s SessionStart and SessionEnd hook
  {cmd} completion powershell
                       print a script that completes {cmd}'s commands, for
                       a PowerShell profile to run through Invoke-Expression
  {cmd} ext            install, update, list or remove signed extensions
  {cmd} workspace list
                       list the workspaces, with their IDs and main folders
  {cmd} workspace export WORKSPACE [--out FILE] [--no-chats]
                       write a workspace with its chats for Import
                       Workspace… in {name} on another computer
  {cmd} package install ZIP [--personal] [--workspace DIR] [--dry-run]
                       install or update a package of skills, for you in
                       every workspace or in one workspace
  {cmd} package status [--workspace DIR]
                       list the packages installed for you and in a
                       workspace
  {cmd} package remove [--personal [--name NAME]] [--workspace DIR]
                       remove an installed package, backing up its files
  {cmd} version        print the version
  {cmd} identity       print the product, this program's name and the
                       version as one line of JSON, for the window

{homevar} sets the folder that holds the bus (default: ~/{home}).
`)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	// A command the product hands to another of its programs goes there
	// before this program's own commands are looked at (forward.go).
	if program, ok := forwarded(os.Args[1]); ok {
		os.Exit(forward(program, os.Args[1:]))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var err error
	switch os.Args[1] {
	case "mcp":
		err = runMCP(ctx, os.Args[2:])
	case "steering-hook":
		err = helpercompat.CheckEnvironment(ctx, helpercompat.Steering)
		if err == nil {
			err = withBus(func(b *bus.Bus) error { return hooks.Steering(ctx, b, os.Stdin, os.Stdout) })
		}
	case "hook":
		err = helpercompat.CheckEnvironment(ctx, helpercompat.Steering)
		if err == nil {
			err = withBus(func(b *bus.Bus) error { return hooks.Run(ctx, b, os.Stdin, os.Stdout) })
		}
	case "serve":
		err = serve(ctx, os.Args[2:])
	case "open":
		err = open(ctx, os.Args[2:])
	case "browser-sessions":
		err = withBus(func(b *bus.Bus) error { return browserSessions(ctx, b, os.Args[2:], os.Stdout) })
	case "send":
		err = send(ctx, os.Args[2:])
	case "claude":
		err = launchClaude(os.Args[2:])
	case "codex":
		err = launchCodex(ctx, os.Args[2:])
	case "ext":
		err = extensionCommand(ctx, os.Args[2:])
	case "workspace":
		err = workspaceCommand(os.Args[2:], os.Stdout)
	case "package":
		err = packageCommand(os.Args[2:], os.Stdout)
	case "install":
		err = install()
	case "foundation-upgrade":
		err = foundationUpgrade(ctx, os.Args[2:], os.Stdout, foundationUpgradeDeps{})
	case "setup":
		err = printHookSetup()
	case "completion":
		err = completion(os.Args[2:])
	case "version":
		fmt.Println(product.CommandProgram, mcpserver.Version)
	case programs.IdentityCommand:
		fmt.Println(programs.Identity{Product: product.ID, Program: product.CommandProgram, Version: mcpserver.Version}.Line())
	case "help", "-h", "--help":
		fmt.Print(usage + forwardedUsage())
	default:
		fmt.Fprintf(os.Stderr, "%s: unknown command %q\n\n%s", product.CommandProgram, os.Args[1], usage+forwardedUsage())
		os.Exit(2)
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, product.CommandProgram+":", err)
		os.Exit(1)
	}
}

// commands are the first arguments completion offers.
var commands = []string{"ext", "workspace", "package", "install", "foundation-upgrade", "setup", "serve", "open", "send", "claude", "codex", "mcp", "hook", "completion", "version", "identity", "help"}

// completion prints a PowerShell script that registers a completer for
// dinah's commands, through PowerShell's documented Register-ArgumentCompleter.
func completion(args []string) error {
	if len(args) != 1 || args[0] != "powershell" {
		return errors.New("usage: " + product.CommandProgram + " completion powershell")
	}
	all := append([]string{}, commands...)
	for _, c := range profile.Current().ProgramCommands {
		if !slices.Contains(all, c.Name) {
			all = append(all, c.Name)
		}
	}
	quoted := make([]string, len(all))
	for i, c := range all {
		quoted[i] = "'" + c + "'"
	}
	fmt.Printf(`Register-ArgumentCompleter -Native -CommandName %[1]s, %[1]s.exe -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    if ($commandAst.CommandElements.Count -gt 2 -or ($commandAst.CommandElements.Count -eq 2 -and $wordToComplete -eq '')) { return }
    @(%[2]s) | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
}
`, product.CommandProgram, strings.Join(quoted, ", "))
	return nil
}

func withBus(f func(*bus.Bus) error) error {
	if err := helpercompat.CheckEnvironment(context.Background(), helpercompat.Bus); err != nil {
		return err
	}
	b, err := bus.Open()
	if err != nil {
		return err
	}
	defer b.Close()
	return f(b)
}

func serve(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", server.DefaultAddr, "the loopback address and port to serve on")
	noBrowser := fs.Bool("no-browser", false, "do not open the browser")
	fs.Parse(args)
	srv, err := server.Start(ctx, *addr)
	if err != nil {
		return err
	}
	defer srv.Close()
	u, err := srv.SigninURL(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("%s is at http://%s/\n", product.Name, *addr)
	if *noBrowser {
		fmt.Printf("Sign a browser in within two minutes at %s\n", u)
	} else if err := browse(u); err != nil {
		fmt.Printf("Open %s within two minutes to sign in.\n", u)
	}
	return srv.Serve(ctx)
}

func open(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("open", flag.ExitOnError)
	addr := fs.String("addr", server.DefaultAddr, "the address the page is served on")
	fs.Parse(args)
	return withBus(func(b *bus.Bus) error {
		u, err := web.SigninURL(ctx, b, *addr)
		if err != nil {
			return err
		}
		if err := browse(u); err != nil {
			fmt.Printf("Open %s within two minutes to sign in.\n", u)
		}
		return nil
	})
}

// browse opens a URL in the default browser through each platform's
// documented command for opening a document.
func browse(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", u)
	case "darwin":
		cmd = exec.Command("open", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	return cmd.Start()
}

func send(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return errors.New("usage: " + product.CommandProgram + " send TO TEXT")
	}
	return withBus(func(b *bus.Bus) error {
		m, err := b.Send(ctx, bus.Sender{}, args[0], strings.Join(args[1:], " "), nil, 0)
		if err != nil {
			return err
		}
		fmt.Printf("Sent as message %d to %s.\n", m.ID, m.ToPerson)
		return nil
	})
}

// install copies the running binary to the product's program folder
// (internal/programs) and, when run from Dinah's source folder, builds the
// window program there too, which then finishes the installation
// (cmd/dinah-desktop/install_step.go).
func install() error {
	dir, err := programs.CurrentFolder()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	required, err := buildpolicy.Toolchain()
	if err != nil {
		return err
	}
	list := []installProgram{{self, filepath.Join(dir, programs.FileName(product.CommandProgram))}}

	if _, err := os.Stat(filepath.Join("cmd", "dinah-desktop", "main.go")); err != nil {
		if err := installPrograms(list, required); err != nil {
			return err
		}
		fmt.Printf("Run this from %[1]s's source folder to install the %[1]s window too.\n", product.Name)
		return nil
	}
	tmp, err := os.MkdirTemp("", product.WindowProgram+"-")
	if err != nil {
		return err
	}
	keepBuild := false
	defer func() {
		if !keepBuild {
			os.RemoveAll(tmp)
		}
	}()
	built := filepath.Join(tmp, programs.FileName(product.WindowProgram))
	args := []string{"build", "-tags", "desktop,production", "-o", built}
	// The window is built as the product this command line is: its profile,
	// when one was injected, goes on to the build (internal/profile).
	var ldflags []string
	if runtime.GOOS == "windows" {
		ldflags = append(ldflags, "-H windowsgui")
	}
	if encoded := profile.Injected(); encoded != "" {
		ldflags = append(ldflags, "-X studio/internal/profile.injected="+encoded)
	}
	if len(ldflags) > 0 {
		args = append(args, "-ldflags", strings.Join(ldflags, " "))
	}
	cmd := exec.Command("go", append(args, "./cmd/dinah-desktop")...)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("building the %s window: %w", product.Name, err)
	}
	dst := filepath.Join(dir, programs.FileName(product.WindowProgram))
	// The relay program is installed beside the window program, so that the
	// window registers it as the helper of its chats (cmd/dinah-desktop/relay_bus.go).
	// Both are built here, by the same toolchain, and installed together.
	if product.RelayProgram != "" {
		relay := filepath.Join(tmp, programs.FileName(product.RelayProgram))
		args := []string{"build", "-trimpath", "-o", relay}
		if runtime.GOOS == "windows" {
			args = append(args, "-ldflags", "-H windowsgui")
		}
		build := exec.Command("go", append(args, "./cmd/dinah-mcp-relay")...)
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		build.Stdout, build.Stderr = os.Stdout, os.Stderr
		if err := build.Run(); err != nil {
			return fmt.Errorf("building the %s relay program: %w", product.Name, err)
		}
		list = append(list, installProgram{relay, filepath.Join(dir, programs.FileName(product.RelayProgram))})
	}
	// The window is watched for updates, so place its relay first.
	list = append(list, installProgram{built, dst})
	if err := installProgramsChecked(list, required, func() error {
		if err := checkInstallStartup(built, self, tmp, (*exec.Cmd).Run); err != nil {
			keepBuild = true
			return fmt.Errorf("refusing to replace installed programs: %w; startup evidence is in %s", err, tmp)
		}
		return nil
	}); err != nil {
		return err
	}
	// The window finishes the installation itself: the stand-alone document
	// applications, the Start menu, the programs an earlier installation
	// left in the home folder's bin, and the PATH
	// (cmd/dinah-desktop/install_step.go). A failure there leaves the
	// programs installed and is reported.
	finish := exec.Command(dst, "--install")
	finish.Stdout, finish.Stderr = os.Stdout, os.Stderr
	if err := finish.Run(); err != nil {
		return fmt.Errorf("the programs were copied but installation was not finished: %w", err)
	}
	fmt.Printf("Installed in %s. Close the %s window and start it again to use it.\n", dir, product.Name)
	return nil
}

// runMCP serves MCP for one session. Claude Code starts it with no flags and
// its hooks identify the session; a Dinah launcher passes --session.
func runMCP(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	session := fs.String("session", "", "the session a "+product.Name+" launcher registered")
	fs.Parse(args)
	return withBus(func(b *bus.Bus) error {
		if *session == "" && bus.Hosted() {
			return mcpserver.NewIdle(b).Run(ctx)
		}
		if *session == "" {
			return mcpserver.New(b).Run(ctx)
		}
		if _, err := b.Session(ctx, *session); err != nil {
			return err
		}
		return mcpserver.NewLaunched(b, *session).Run(ctx)
	})
}

// launchCodex starts an interactive Codex session in the current folder with
// Dinah's MCP server attached for this launch only, through Codex's
// documented -c overrides of mcp_servers keys, so the person's Codex config
// is not changed. The launcher registers the session on the bus and passes
// its ID to the server; Codex documents no way to wake an idle session, so
// the agent reads its messages when it next takes a turn.
func launchCodex(ctx context.Context, args []string) error {
	codex, err := places.LookPath("codex")
	if err != nil {
		return errors.New("codex is not on the PATH")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	id := "dinah-" + rand.Text()
	return withBus(func(b *bus.Bus) error {
		s, err := b.RegisterSession(ctx, id, cwd, "Codex")
		if err != nil {
			return err
		}
		defer b.EndSession(context.Background(), id)
		fmt.Printf("On the bus as %s.\n", s.Address())
		// Each -c value is one argument, so no shell quoting applies; the
		// values are TOML, as Codex documents.
		cmd := exec.Command(codex, append([]string{
			"-c", "mcp_servers.dinah.command=" + tomlString(exe),
			"-c", `mcp_servers.dinah.args=["mcp", "--session", ` + tomlString(id) + `]`,
		}, args...)...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	})
}

// tomlString quotes s as a TOML basic string.
func tomlString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// launchClaude starts an interactive Claude Code session in the current
// folder with Dinah loaded as a development channel, so the bus can wake
// it. Custom channels need the development flag during the channels research
// preview. The opening prompt fires the UserPromptSubmit hook, which tells
// the bus which session this is; until then the doorbell cannot find it.
func launchClaude(args []string) error {
	claude, err := places.LookPath("claude")
	if err != nil {
		return errors.New("claude is not on the PATH")
	}
	if len(args) == 0 {
		args = []string{"You are live on the " + product.Name + " bus. Call the dinah whoami tool and say in one line who you are. Then wait; messages will wake you."}
	}
	// The development-channels flag takes every argument after it as a
	// channel entry, so it goes last.
	cmd := exec.Command(claude, append(args, "--dangerously-load-development-channels", "server:dinah")...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// HookConfig returns the hooks block for Claude Code's settings that joins
// every session to the bus.
func HookConfig(exe string) map[string]any {
	command := func() []any {
		return []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": exe, "args": []any{"hook"}}}}}
	}
	deliver := func(event string) []any {
		input := map[string]any{"session_id": "${session_id}", "event": event, "cwd": "${cwd}"}
		// The prompt carries the marker that ties a chat in Dinah's window
		// to its agent's own session, for steering it mid-turn.
		if event == "UserPromptSubmit" {
			input["prompt"] = "${prompt}"
		}
		// A subagent's start and stop say which subagent, so that what waits
		// for the agent is not handed to a subagent's tool call
		// (bus/subagents.go). The field is in the input of these two events
		// and is asked for in no other, where it may be absent.
		if event == "SubagentStart" || event == "SubagentStop" {
			input["agent_id"] = "${agent_id}"
		}
		return []any{map[string]any{"hooks": []any{map[string]any{
			"type": "mcp_tool", "server": "dinah", "tool": "hook_deliver", "input": input,
		}}}}
	}
	return map[string]any{
		"SessionStart":     command(),
		"SessionEnd":       command(),
		"UserPromptSubmit": deliver("UserPromptSubmit"),
		"PostToolUse":      command(),
		"Stop":             deliver("Stop"),
		"SubagentStart":    deliver("SubagentStart"),
		"SubagentStop":     deliver("SubagentStop"),
	}
}

// printHookSetup prints what to add to Claude Code to join every session to
// the bus, for "setup".
func printHookSetup() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	settings := map[string]any{
		"hooks":       HookConfig(exe),
		"permissions": map[string]any{"allow": []any{"mcp__dinah", "mcp__dinah-bus"}},
	}
	out, _ := json.MarshalIndent(settings, "", "  ")
	fmt.Printf(`To join every Claude Code session to the bus:

1. Register the MCP server for all your projects:

   claude mcp add --scope user dinah -- "%s" mcp

2. Merge these hooks and this permission into ~/.claude/settings.json,
   alongside whatever is already there:

%s

3. Run "%s serve" to see the bus's page.

Sessions that are already running join when they are restarted.
`, exe, out, product.CommandProgram)
	return nil
}
