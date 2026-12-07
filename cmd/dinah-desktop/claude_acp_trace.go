package main

import (
	"io"
	"os"
)

// The Claude protocol trace is on when the launch opt-in is set or the settings
// file has claudeProtocolTrace, read when a Claude connection starts, so the key
// needs no relaunch. Otherwise the connection keeps a nil trace writer and the
// protocol's disabled-trace fast path.
func (a *App) claudeACPTrace() io.Writer {
	a.mu.Lock()
	setting := a.settings.ClaudeProtocolTrace
	a.mu.Unlock()
	if !setting && os.Getenv(product.EnvPrefix+"CLAUDE_ACP_TRACE") != "1" {
		return nil
	}
	return a.logs().trace
}
