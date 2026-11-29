package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"studio/internal/desktopprofile"
)

// Profiling is startup-only and has no page, agent or applet control surface.
func (a *App) startDesktopProfile(ctx context.Context) error {
	a.profileMu.Lock()
	defer a.profileMu.Unlock()
	if a.profileClosed {
		return errors.New("desktop profiling owner has closed")
	}
	if a.profileServer != nil {
		return nil
	}
	value := os.Getenv(product.EnvPrefix + "DESKTOP_PROFILE")
	if value == "" {
		return nil
	}
	enabled, err := strconv.ParseBool(value)
	if err != nil {
		return fmt.Errorf("%sDESKTOP_PROFILE must be a boolean", product.EnvPrefix)
	}
	if !enabled {
		return nil
	}
	s, err := desktopprofile.Start(ctx, desktopprofile.Config{Enabled: true, Directory: filepath.Join(configDir(), "diagnostics", "profiling")})
	if err != nil {
		return err
	}
	a.profileServer = s
	// The filename has an independent nonce. Its contents alone hold the token.
	logf("core", "info", "desktop profiling receipt: %s", s.ReceiptPath())
	return nil
}

func (a *App) closeDesktopProfile() {
	a.profileMu.Lock()
	a.profileClosed = true
	s := a.profileServer
	a.profileServer = nil
	a.profileMu.Unlock()
	if s != nil {
		s.Close()
	}
}
