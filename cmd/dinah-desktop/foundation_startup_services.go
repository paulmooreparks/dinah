package main

import (
	"studio/internal/setup"
	"sync"
)

// foundationStartupServices joins deferred work before its dependencies close.
// CompleteShellStartup owns admission; callbacks unwind in reverse start order.
type foundationStartupServices struct {
	mu      sync.Mutex
	cleanup []func()
	done    chan struct{}
	closed  bool
}

func (s *foundationStartupServices) keep(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		panic("foundation startup registered work after shutdown")
	}
	s.cleanup = append(s.cleanup, f)
}
func (s *foundationStartupServices) run(f func()) {
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	s.keep(func() { <-done })
}
func (s *foundationStartupServices) close() {
	s.mu.Lock()
	if s.closed {
		done := s.done
		s.mu.Unlock()
		<-done
		return
	}
	s.closed = true
	s.done = make(chan struct{})
	done, cleanup := s.done, s.cleanup
	s.cleanup = nil
	s.mu.Unlock()
	defer close(done)
	for i := len(cleanup) - 1; i >= 0; i-- {
		cleanup[i]()
	}
}

// Timing records the startup operation itself, separately from the lifetime of
// any background service it starts. Publication uses the existing probe owner.
func (a *App) timeFoundationService(name string) func() {
	p := a.startupServiceProbe()
	if p == nil || !p.phaseLogs && !p.serviceTimings {
		return func() {}
	}
	publish := func(edge string) {
		p.mark("service" + name + edge)
		if p.serviceTimings {
			if err := p.write(); err != nil {
				logf("core", "warning", "service timing receipt could not be updated: %v", err)
			}
		}
	}
	publish("Started")
	return func() { publish("Completed") }
}
func (a *App) runFoundationService(name string, work func()) {
	p := a.startupServiceProbe()
	if p == nil || !p.phaseLogs && !p.serviceTimings {
		a.foundationServices.run(work)
		return
	}
	a.foundationServices.run(func() { defer a.timeFoundationService(name)(); work() })
}
func (a *App) startFoundationSharedServices() {
	s := &a.foundationServices
	logf("core", "info", "%s %s started", product.Name, shownVersion())
	logRestartWait()
	a.runFoundationService("FeatureNotice", func() {
		if err := a.keepWhatsNew(); err != nil {
			logf("core", "warning", "the first-start feature card could not be kept: %v", err)
		}
	})
	a.runFoundationService("TerminalNotice", a.restoreTerminalShutdownNotice)
	finish := a.timeFoundationService("HostNotices")
	a.startHostNotices()
	finish()
	s.keep(a.notices.close)
	finish = a.timeFoundationService("SourceChanges")
	a.hearSourceChanges()
	finish()
	s.keep(a.stopSourceChanges)
	a.runFoundationService("DraftSweep", a.sweepDrafts)
	a.runFoundationService("StandardFiles", a.installStandardFiles)
	a.runFoundationService("AgentLogPrune", pruneAgentLogs)
	a.runFoundationService("ProgramSweep", sweepSetAsideAtStart)
	a.runFoundationService("ClaudeAdapter", a.catchUpClaudeAdapter)
	host := a.appletHostService()
	// Maintenance may lazily create the extension manager. It outlives the host
	// callbacks, then closes before the stores used by those callbacks close.
	s.keep(func() {
		a.mu.Lock()
		extensions := a.extensions
		a.mu.Unlock()
		if extensions != nil {
			_ = extensions.Close()
		}
	})
	finish = a.timeFoundationService("AppletMaintenanceLaunch")
	if err := host.StartMaintenance(); err != nil {
		logf("core", "warning", "applet maintenance could not start: %v", err)
	}
	finish()
	s.keep(host.Close)
}
func (a *App) startFoundationUpdateWatchers() {
	stop := make(chan struct{})
	var workers sync.WaitGroup
	workers.Add(1)
	go func() { defer workers.Done(); defer a.timeFoundationService("UpdateWatch")(); a.watchUpdates(stop) }()
	if len(setup.SourceIDs()) > 0 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer a.timeFoundationService("PackageUpdateWatch")()
			a.watchPackageUpdates(stop)
		}()
	}
	a.foundationServices.keep(func() { close(stop); workers.Wait() })
}
