package main

import (
	"io"
	"os"
)

// The child-process launch opt-in adds no persistent setting. Disabled launches
// retain a nil trace writer and the protocol's disabled-trace fast path.
func (a *App) claudeACPTrace() io.Writer {
	if os.Getenv(product.EnvPrefix+"CLAUDE_ACP_TRACE") != "1" {
		return nil
	}
	return a.logs().trace
}
