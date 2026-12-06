package sessionhost

import (
	"context"
	_ "embed"
)

//go:embed provider_binding.go
var ProviderBindingSource []byte

// NativeAttachment is the active native address of one stable conversation.
// Its immutable value is published while the attachment write lock is held.
type NativeAttachment struct {
	Provider, NativeID, ProviderSessionID string
	Generation                            int64
	Connection                            Connection `json:"-"`
}

// NativeConnection retains the transport that allocated an activated native ID.
// A provider replacement must never inherit that native address.
func (c *Conversation) NativeConnection() Connection {
	if current := c.attachment.Load(); current != nil {
		return current.Connection
	}
	return nil
}

func (c *Conversation) ReadNativeAttachment() func() { c.binding.RLock(); return c.binding.RUnlock }

// TryReadNativeAttachment returns an existing read lease only if immediately
// available. Failure establishes no cause and grants no attachment access.
func (c *Conversation) TryReadNativeAttachment() (func(), bool) {
	if !c.binding.TryRLock() {
		return nil, false
	}
	return c.binding.RUnlock, true
}
func (c *Conversation) WriteNativeAttachment() func() { c.binding.Lock(); return c.binding.Unlock }

// ActivateNativeAttachment changes only the provider address and capture generation.
// The host has already committed the attachment and holds WriteNativeAttachment.
// Background tasks and subagents belong to the native session that reported them.
// When the new attachment is another session, the old one's updates are refused
// from now on, so its tasks could never end; they are dropped, and the new session
// reports its own. Reattaching the same session keeps them.
func (c *Conversation) ActivateNativeAttachment(current NativeAttachment) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A chat made in this run has no attachment yet; its identity says which session it runs.
	if c.Provider() != current.Provider || c.NativeID() != current.NativeID {
		c.details.ClearBackgroundLocked()
	}
	c.foundationGeneration = current.Generation
	c.pendingOptions = nil
	c.attachment.Store(&current)
}

func (c *Conversation) beginProviderRun() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.beginProviderRunLocked()
}

func (c *Conversation) beginProviderRunLocked() {
	if c.providerRuns == 0 {
		c.providerRunsDone = make(chan struct{})
	}
	c.providerRuns++
}
func (c *Conversation) endProviderRun() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.providerRuns--
	if c.providerRuns == 0 {
		close(c.providerRunsDone)
		c.providerRunsDone = nil
	}
}

// WaitProviderRuns waits for native submission and its final capture commit.
// The caller first marks the conversation as switching to prevent new admission.
func (c *Conversation) WaitProviderRuns(ctx context.Context) error {
	c.mu.Lock()
	done := c.providerRunsDone
	c.mu.Unlock()
	if done == nil {
		return ctx.Err()
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// AdmitProviderRun closes the gap between send admission and worker startup.
// An ordinary prompt arriving after the switch gate closes stays queued.
func (c *Conversation) AdmitProviderRun(p *Prompt) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.foundationCapture != nil && c.activity.SwitchingLocked() {
		if p != nil {
			c.activity.EnqueueLocked(*p)
		}
		c.activity.ReleaseWorkLocked()
		return false
	}
	c.beginProviderRunLocked()
	return true
}
func (c *Conversation) QueueDuringProviderSwitch(p Prompt) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.foundationCapture == nil || !c.activity.SwitchingLocked() || c.activity.SupersededLocked() {
		return false
	}
	c.activity.EnqueueLocked(p)
	return true
}
func (c *Conversation) FoundationSwitching() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.foundationCapture != nil && c.activity.SwitchingLocked()
}
