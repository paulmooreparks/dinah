package main

// ShellState contains the stored settings needed to draw the shell and its
// directory. The later full State request resolves service-backed identity.
func (a *App) ShellState() State {
	if a.foundation == nil {
		return a.State()
	}
	return a.stateSnapshot("")
}

// CompleteShellStartup starts services after the page's first rendering
// opportunity. The existing worker owner joins this work during shutdown.
func (a *App) CompleteShellStartup() {
	if a.foundation == nil || a.ctx == nil {
		return
	}
	a.shellServicesOnce.Do(func() {
		a.turnIO().StartWork(func() { a.startFoundationServices(a.ctx) })
	})
}
