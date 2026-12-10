package sessionhost

// StatusObservation captures display state without changing admission policy.
// The private stamp prevents a projection of an earlier prompt or attachment
// from being installed as the current conversation's state.
type StatusObservation struct {
	State State
	stamp statusStamp
}

type statusStamp struct {
	owner                            *Conversation
	attachment                       *NativeAttachment
	request                          *promptStatus
	turn                             uint64
	active, open, parked, background bool
	local                            ChatExec
}

func (c *Conversation) statusStampLocked() statusStamp {
	return c.statusStampForLocked(c.statusStateLocked())
}

func (c *Conversation) statusStateLocked() State {
	st := c.stateLocked()
	st.Working = c.promptOutstandingLocked() && st.Open && !st.Parked
	return st
}

func (c *Conversation) statusStampForLocked(st State) statusStamp {
	return statusStamp{local: st.LocalExec(), owner: c, attachment: c.attachment.Load(), request: c.statusPrompt, turn: c.turns.generation, active: c.promptOutstandingLocked(), open: c.activity.OpenLocked(), parked: c.activity.ParkedLocked(), background: c.activity.BackgroundLocked()}
}

type promptStatus struct {
	attachment      *NativeAttachment
	turn            uint64
	permissionTools permissionToolContext
}

func (c *Conversation) promptOutstandingLocked() bool {
	p := c.statusPrompt
	return p != nil && p.attachment == c.attachment.Load() && p.turn == c.turns.generation
}

// BeginPromptStatus brackets only the native prompt RPC, independently of
// preparation, admission and capture finalization. A superseded completion
// cannot end the current attachment's later request.
func (c *Conversation) BeginPromptStatus() func() {
	c.mu.Lock()
	p := &promptStatus{attachment: c.attachment.Load(), turn: c.turns.generation}
	c.statusPrompt = p
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.statusPrompt == p {
			c.statusPrompt = nil
		}
	}
}

func (c *Conversation) ObserveStatus() StatusObservation {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.statusStateLocked()
	return StatusObservation{State: st, stamp: c.statusStampForLocked(st)}
}

func (o StatusObservation) Current() bool {
	if o.stamp.owner == nil {
		return false
	}
	c := o.stamp.owner
	c.mu.Lock()
	defer c.mu.Unlock()
	return o.stamp == c.statusStampLocked()
}

// CurrentFor also rejects a replaced conversation with the same logical ID.
func (o StatusObservation) CurrentFor(c *Conversation) bool {
	if o.stamp.owner != c {
		return false
	}
	return c == nil || o.Current()
}

// RecordStatus validates and installs a display projection in one acquisition.
func (c *Conversation) RecordStatus(o StatusObservation, st *ChatState, team *StateCounts) (changed, current bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if o.stamp != c.statusStampLocked() {
		return false, false
	}
	// The last immediate snapshot may have escaped with a local projection.
	// An unchanged app-owned failure/approval must replace that snapshot too.
	changed = !sameState(c.state, st) || !sameState(c.projectedStateLocked(o.stamp), st) || !sameCounts(c.team, team)
	c.state, c.team = copyState(st), copyCounts(team)
	c.stateStatus = o.stamp
	return changed, true
}

// displayInfoLocked keeps mutable reservation state out of published Working.
// A cached application projection is used only for its captured prompt epoch
// and local execution facts.
func (c *Conversation) displayInfoLocked() Info {
	st := c.statusStateLocked()
	info := st.Info
	stamp := c.statusStampForLocked(st)
	info.State = c.projectedStateLocked(stamp)
	return info
}

func (c *Conversation) projectedStateLocked(stamp statusStamp) *ChatState {
	if c.stateStatus == stamp {
		return copyState(c.state)
	}
	state := ChatState{Life: LifeClosed}
	if stamp.open && !stamp.parked {
		state.Life, state.Window = LifeOpen, !stamp.background
		local := stamp.local
		state.Exec = &local
	}
	return &state
}
