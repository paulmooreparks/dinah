package main

import "studio/internal/sessionhost"

// The attachment retains its allocating transport after a switch. Falling back
// to the provider map is only for runtimes created before an explicit binding.
func (a *App) foundationConnectionLocked(s *Session) agentConnection {
	if conn := s.NativeConnection(); conn != nil {
		return conn
	}
	if p := a.runtime.ProviderLocked(s.Provider()); p != nil {
		return p.Connection()
	}
	return nil
}

// Lock the candidate outside App.mu, then revalidate its native address. The
// switch's write lock drains complete callbacks before the export fence.
func (a *App) foundationAcquireIncoming(conn sessionhost.Connection, native string) (string, func(), bool) {
	if a.foundation == nil {
		return native, func() {}, true
	}
	a.mu.Lock()
	var candidate *Session
	for _, s := range a.runtime.ConversationsLocked() {
		if s.Open() && s.NativeID() == native && a.foundationConnectionLocked(s) == conn {
			candidate = s
			break
		}
	}
	a.mu.Unlock()
	if candidate == nil {
		return "", nil, false
	}
	release := candidate.ReadNativeAttachment()
	a.mu.Lock()
	current := a.runtime.ConversationLocked(candidate.ID())
	valid := current == candidate && candidate.Open() && candidate.NativeID() == native && a.foundationConnectionLocked(candidate) == conn
	a.mu.Unlock()
	if !valid {
		release()
		return "", nil, false
	}
	return candidate.ID(), release, true
}
