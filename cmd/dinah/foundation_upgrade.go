package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"studio/internal/acp"
	"studio/internal/foundation"
)

type upgradeWriter struct {
	Name string `json:"name"`
	PID  int    `json:"pid"`
}
type foundationUpgradeDeps struct {
	writers func(context.Context, string) ([]upgradeWriter, error)
}

// This is an operator-only offline command. The confirmation supplies the
// procedural exclusion; process inspection can only find known counterexamples.
func foundationUpgrade(ctx context.Context, args []string, out io.Writer, deps foundationUpgradeDeps) error {
	flags := flag.NewFlagSet("foundation-upgrade", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	root := flags.String("profile", "", "explicit absolute profile path")
	confirmed := flags.Bool("confirmed-offline", false, "operator confirms all profile writers are closed and concurrent launch is excluded")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if !*confirmed || *root == "" || flags.NArg() != 0 {
		return errors.New("usage: foundation-upgrade --profile ABSOLUTE-PATH --confirmed-offline; close all profile writers and disable automatic launch first")
	}
	if !filepath.IsAbs(*root) {
		return errors.New("the offline upgrade requires an explicit absolute profile path")
	}
	clean := filepath.Clean(*root)
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return err
	}
	if !strings.EqualFold(clean, resolved) {
		return errors.New("the offline profile path must not traverse symbolic links or junctions")
	}
	info, err := os.Stat(clean)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("the profile path must name a directory")
	}
	query := deps.writers
	if query == nil {
		query = knownUpgradeWriters
	}
	err = foundation.UpgradeOffline(ctx, clean, func(ctx context.Context) (func(), error) {
		writers, err := query(ctx, clean)
		if err != nil {
			return nil, fmt.Errorf("process inspection failed; offline upgrade refused: %w", err)
		}
		if len(writers) != 0 {
			var names []string
			for _, writer := range writers {
				names = append(names, fmt.Sprintf("%s (PID %d)", writer.Name, writer.PID))
			}
			return nil, fmt.Errorf("known profile writers remain: %s; close them before the offline upgrade", strings.Join(names, ", "))
		}
		// The operator's confirmation, not this census, excludes concurrent launch.
		return func() {}, nil
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "The offline foundation schema-5 upgrade completed.")
	return err
}

const upgradeProcessQuery = `
$ErrorActionPreference='Stop'
$all=@(Get-CimInstance -ClassName Win32_Process -Property Name,ProcessId,CommandLine -ErrorAction Stop)
if ($all.Count -eq 0) { throw 'Process inspection returned no processes.' }
$names=@('dinah','dinah-desktop','dinah-mcp-relay','yavc-editor','yavc-docs','yavc-slides','yavc-diagrams')
$names+=@($env:DINAH_UPGRADE_PROGRAM_NAMES | ConvertFrom-Json)
$blocked=@(foreach ($p in $all) {
 if ($p.ProcessId -eq [int]$env:DINAH_UPGRADE_SELF_PID) { continue }
 $name=[IO.Path]::GetFileNameWithoutExtension([string]$p.Name).ToLowerInvariant()
 $references=-not [string]::IsNullOrWhiteSpace([string]$p.CommandLine) -and ([string]$p.CommandLine).IndexOf($env:DINAH_UPGRADE_TARGET,[StringComparison]::OrdinalIgnoreCase) -ge 0
 if ($names -contains $name -or $references) { @{name=[string]$p.Name;pid=[int]$p.ProcessId} }
})
ConvertTo-Json -InputObject $blocked -Compress
`

func knownUpgradeWriters(ctx context.Context, root string) ([]upgradeWriter, error) {
	if runtime.GOOS != "windows" {
		return nil, errors.New("known-writer inspection for this offline helper is currently available only on Windows")
	}
	return runUpgradeProcessQuery(ctx, root, upgradeProcessQuery)
}

func runUpgradeProcessQuery(ctx context.Context, root, script string) ([]upgradeWriter, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	names, _ := json.Marshal([]string{product.CommandProgram, product.WindowProgram, "dinah-mcp-relay"})
	cmd := exec.CommandContext(ctx, "pwsh", "-NoProfile", "-NonInteractive", "-Command", script)
	acp.HideWindow(cmd)
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(os.Environ(), "DINAH_UPGRADE_TARGET="+root, "DINAH_UPGRADE_SELF_PID="+strconv.Itoa(os.Getpid()), "DINAH_UPGRADE_PROGRAM_NAMES="+string(names))
	var data bytes.Buffer
	cmd.Stdout = &upgradeOutput{buffer: &data, remaining: 1 << 20}
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	var writers []upgradeWriter
	if err := json.Unmarshal(data.Bytes(), &writers); err != nil {
		return nil, err
	}
	return writers, nil
}

type upgradeOutput struct {
	buffer    *bytes.Buffer
	remaining int
}

func (w *upgradeOutput) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		return 0, errors.New("process inspection output exceeded its bound")
	}
	w.remaining -= len(p)
	return w.buffer.Write(p)
}
