package sessionhost

// admitProviderRun joins the host operation boundary before counting a runner.
// The host releases that boundary before any provider call or final commit.
func (t *TurnIO) admitProviderRun(s *Conversation, p *Prompt) bool {
	register := func() bool { return s.AdmitProviderRun(p) }
	if t.host.RegisterProviderRun == nil {
		return register()
	}
	admitted, err := t.host.RegisterProviderRun(s, register)
	if err == nil {
		return admitted
	}
	// A rejected stale/deleted attachment cannot persist a queue after erasure.
	s.ReleaseWork()
	if p != nil {
		p.Resolve(End{StopReason: "error", Err: err})
	}
	EmitChat(t.host.Emit, s, EventTurn, map[string]any{"sessionId": s.ID(), "stopReason": "error", "error": err.Error()})
	return false
}

// ProviderRunAttachment reads the capture identity together with its generation.
// The host compares this snapshot again inside its serialized registration.
func (c *Conversation) ProviderRunAttachment() (string, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ProviderSessionID(), c.foundationGeneration
}
