package main

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// nativeStartupProbe is an opt-in extension of the existing hidden shell hook.
// It writes content-free timing evidence to the caller's existing receipt path.
type nativeStartupProbe struct {
	mu               sync.Mutex
	path             string
	began            time.Time
	phases           map[string]float64
	calls            map[string]nativeStartupCall
	ready            *NativeStartupReport
	receipt          *os.File
	closed           bool
	publicationError string
	serviceTimings   bool
	phaseLogs        bool
}
type nativeStartupCall struct {
	Started, Completed              int
	TotalMS, MaxMS                  float64
	FirstStartedMS, LastCompletedMS float64
}

func (a *App) startupProbe() *nativeStartupProbe {
	if a.startupProgress != nil {
		return a.startupProgress
	}
	return a.nativeStartup
}

func (a *App) startupServiceProbe() *nativeStartupProbe {
	if a.nativeStartup != nil {
		return a.nativeStartup
	}
	return a.startupProgress
}

type NativeStartupReport struct {
	UIStateReady        bool               `json:"uiStateReady"`
	LayoutSettled       bool               `json:"layoutSettled"`
	ShellDirectoryReady bool               `json:"shellDirectoryReady"`
	DirectoryReady      bool               `json:"directoryReady"`
	StartScreenHidden   bool               `json:"startScreenHidden"`
	Visibility          string             `json:"visibility"`
	TimeOriginMS        float64            `json:"timeOriginMs"`
	NavigationMS        float64            `json:"navigationMs"`
	DOMContentLoadedMS  float64            `json:"domContentLoadedMs"`
	FrontendPhases      map[string]float64 `json:"frontendPhases"`
}

func prepareNativeStartupProbe(entry string, began, marker, constructed time.Time) (*nativeStartupProbe, error) {
	enabled := os.Getenv(product.EnvPrefix + "NATIVE_STARTUP_PROBE")
	if enabled == "" {
		return nil, nil
	}
	if enabled != "1" || entry == "" || !filepath.IsAbs(entry) || !foundationProfileSelected {
		return nil, errors.New("native startup probe requires the hidden shell hook and a marked profile")
	}
	selected := os.Getenv(product.EnvPrefix + "HOME")
	if selected == "" || !filepath.IsAbs(selected) || filepath.Clean(selected) != filepath.Clean(configDir()) {
		return nil, errors.New("native startup probe requires an explicitly selected profile")
	}
	rel, err := filepath.Rel(filepath.Clean(selected), filepath.Clean(entry))
	if err != nil || rel == "." || rel != ".." && !startsWithParent(rel) {
		return nil, errors.New("native startup receipt must be outside the selected profile")
	}
	info, err := os.Stat(filepath.Dir(entry))
	if err != nil || !info.IsDir() {
		return nil, errors.New("native startup receipt needs an existing directory")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(entry))
	if err != nil {
		return nil, err
	}
	profileRoot, err := filepath.EvalSymlinks(selected)
	if err != nil {
		return nil, err
	}
	resolvedRel, err := filepath.Rel(profileRoot, parent)
	if err != nil || resolvedRel == "." || resolvedRel != ".." && !startsWithParent(resolvedRel) {
		return nil, errors.New("native startup receipt must resolve outside the selected profile")
	}
	entry = filepath.Join(parent, filepath.Base(entry))
	return &nativeStartupProbe{path: entry, began: began, serviceTimings: os.Getenv(product.EnvPrefix+"STARTUP_SERVICE_TIMINGS") == "1", phases: map[string]float64{"markerAccepted": float64(marker.Sub(began)) / float64(time.Millisecond), "appConstructed": float64(constructed.Sub(began)) / float64(time.Millisecond)}, calls: map[string]nativeStartupCall{}}, nil
}
func startsWithParent(path string) bool {
	return len(path) > 3 && path[:3] == ".."+string(filepath.Separator)
}
func (p *nativeStartupProbe) mark(name string) {
	p.markAt(name, time.Now())
}
func (p *nativeStartupProbe) markAt(name string, at time.Time) {
	if p == nil {
		return
	}
	p.mu.Lock()
	if _, seen := p.phases[name]; seen || p.closed {
		p.mu.Unlock()
		return
	}
	elapsed := float64(at.Sub(p.began)) / float64(time.Millisecond)
	p.phases[name] = elapsed
	ordinary := p.phaseLogs
	p.mu.Unlock()
	if ordinary {
		logStartupPhase(name, elapsed)
	}
}
func (p *nativeStartupProbe) observe(name string) func() {
	if p == nil || name == "ReportNativeStartup" {
		return nil
	}
	p.mu.Lock()
	if p.ready != nil {
		p.mu.Unlock()
		return nil
	}
	if len(p.calls) >= 64 {
		if _, ok := p.calls[name]; !ok {
			p.mu.Unlock()
			return nil
		}
	}
	v := p.calls[name]
	if v.Started == 0 {
		v.FirstStartedMS = float64(time.Since(p.began)) / float64(time.Millisecond)
	}
	v.Started++
	p.calls[name] = v
	p.mu.Unlock()
	began := time.Now()
	return func() {
		elapsed := float64(time.Since(began)) / float64(time.Millisecond)
		p.mu.Lock()
		v := p.calls[name]
		v.Completed++
		v.LastCompletedMS = float64(time.Since(p.began)) / float64(time.Millisecond)
		v.TotalMS += elapsed
		if elapsed > v.MaxMS {
			v.MaxMS = elapsed
		}
		p.calls[name] = v
		p.mu.Unlock()
	}
}
func (p *nativeStartupProbe) close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	if p.receipt != nil {
		_ = p.receipt.Close()
		p.receipt = nil
	}
}

func (p *nativeStartupProbe) write() (err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	defer func() {
		if err != nil {
			p.publicationError = err.Error()
			if len(p.publicationError) > 2048 {
				p.publicationError = p.publicationError[:2048]
			}
		}
	}()
	if p.closed {
		return errors.New("native startup receipt publisher is closed")
	}
	elapsed := float64(time.Since(p.began)) / float64(time.Millisecond)
	if ready, exists := p.phases["nativeShellReady"]; exists {
		elapsed = ready
	}
	body, err := json.Marshal(struct {
		Mode           string                       `json:"mode"`
		PID            int                          `json:"pid"`
		MainStarted    time.Time                    `json:"mainStarted"`
		ElapsedMS      float64                      `json:"elapsedMs"`
		Phases         map[string]float64           `json:"phases"`
		Calls          map[string]nativeStartupCall `json:"calls"`
		Ready          *NativeStartupReport         `json:"ready"`
		ServiceTimings bool                         `json:"serviceTimings"`
	}{"native-hidden", os.Getpid(), p.began, elapsed, p.phases, p.calls, p.ready, p.serviceTimings})
	if err != nil {
		return err
	}
	if p.receipt == nil {
		// The caller supplies a fresh receipt name. Exclusive creation refuses
		// existing links/files, and retaining the writer avoids delete sharing.
		p.receipt, err = os.OpenFile(p.path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			return err
		}
	}
	if _, err = p.receipt.WriteAt(body, 0); err != nil {
		return err
	}
	return p.receipt.Truncate(int64(len(body)))
}

// ReportNativeStartup is exposed only to the opted-in authenticated native page.
func (a *App) ReportNativeStartup(report NativeStartupReport) error {
	p := a.startupProbe()
	if p == nil {
		return errors.New("native startup probe is disabled")
	}
	if !report.UIStateReady || !(report.LayoutSettled || report.ShellDirectoryReady && report.DirectoryReady) || !report.StartScreenHidden || len(report.FrontendPhases) > 12 || len(report.Visibility) > 16 {
		return errors.New("native shell is not ready")
	}
	if report.Visibility != "visible" && report.Visibility != "hidden" {
		return errors.New("invalid native document visibility")
	}
	allowed := map[string]bool{"bridgeReady": true, "stateReady": true, "layoutSettled": true, "chatsReady": true, "viewsSettled": true, "pageShown": true, "directoryReturned": true, "directoryReady": true, "shellDirectoryReady": true}
	for name := range report.FrontendPhases {
		if !allowed[name] {
			return errors.New("unknown native startup phase")
		}
	}
	values := []float64{report.TimeOriginMS, report.NavigationMS, report.DOMContentLoadedMS}
	for _, value := range report.FrontendPhases {
		values = append(values, value)
	}
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
			return errors.New("invalid native startup timing")
		}
	}
	p.mu.Lock()
	if p.ready == nil || !p.ready.LayoutSettled || report.LayoutSettled {
		p.ready = &report
	}
	_, shellRecorded := p.phases["nativeShellReady"]
	_, viewsRecorded := p.phases["nativeViewsReady"]
	if !shellRecorded {
		p.phases["nativeShellReady"] = float64(time.Since(p.began)) / float64(time.Millisecond)
	}
	if report.LayoutSettled {
		p.phases["nativeViewsReady"] = float64(time.Since(p.began)) / float64(time.Millisecond)
	}
	path := p.path
	ordinary, shellMS, viewsMS := p.phaseLogs, p.phases["nativeShellReady"], p.phases["nativeViewsReady"]
	p.mu.Unlock()
	if ordinary {
		if !shellRecorded {
			logStartupPhase("nativeShellReady", shellMS)
		}
		if report.LayoutSettled && !viewsRecorded {
			logStartupPhase("nativeViewsReady", viewsMS)
		}
	}
	if path == "" {
		return nil
	}
	if err := p.write(); err != nil {
		logf("startup", "error", "native startup receipt publication failed: %v", err)
		return err
	}
	return nil
}
