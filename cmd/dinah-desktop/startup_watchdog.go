package main

import (
	"encoding/json"
	"os"
	"runtime"
	"time"
)

// Normal startup uses the existing application log. The isolated receipt hook
// additionally preserves publication evidence beside its selected receipt.
func startStartupWatchdog(p *nativeStartupProbe) {
	go func() {
		timer := time.NewTimer(time.Until(p.began.Add(30 * time.Second)))
		defer timer.Stop()
		<-timer.C
		captureStartupStall(p, logStartupStall)
	}()
}

func captureStartupStall(p *nativeStartupProbe, writeLog func([]byte)) {
	state := map[string]any{"pid": os.Getpid(), "at": time.Now(), "mainStarted": p.began, "probeMutexAvailable": false}
	path := ""
	ready := false
	var metadata []byte
	if p.mu.TryLock() {
		if p.closed {
			p.mu.Unlock()
			return
		}
		path, ready = p.path, p.ready != nil && p.ready.LayoutSettled
		state["probeMutexAvailable"] = true
		state["phases"], state["calls"], state["ready"] = p.phases, p.calls, p.ready
		state["publicationError"] = p.publicationError
		metadata, _ = json.Marshal(state)
		p.mu.Unlock()
	} else {
		metadata, _ = json.Marshal(state)
	}
	if path == "" && ready {
		return
	}
	var published []byte
	if path != "" {
		published, _ = os.ReadFile(path)
		var receipt struct {
			PID   int                  `json:"pid"`
			Ready *NativeStartupReport `json:"ready"`
		}
		_ = json.Unmarshal(published, &receipt)
		if receipt.PID == os.Getpid() && receipt.Ready != nil && receipt.Ready.LayoutSettled {
			return
		}
	}
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, len(buf)*2)
	}
	message := append([]byte("Startup readiness was not observed within 30 seconds.\n"), metadata...)
	message = append(message, '\n')
	message = append(message, buf...)
	if path != "" {
		_ = os.WriteFile(path+".watchdog-observed.json", published, 0600)
		_ = os.WriteFile(path+".watchdog-state.json", metadata, 0600)
		_ = os.WriteFile(path+".goroutines.txt", buf, 0600)
	}
	writeLog(message)
}
