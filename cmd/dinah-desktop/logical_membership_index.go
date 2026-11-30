package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sync"
)

// Membership caches only the pure legacy import. It never caches runtime,
// header, lifecycle, model or other display metadata, or mutation authority.
type logicalMembershipIndex struct {
	mu           sync.Mutex
	known        map[string]bool
	results      map[string]logicalMembershipResult
	computations uint64
	bytes        int
}
type logicalMembershipResult struct {
	value LogicalChatMembers
	err   error
}

const membershipCacheEntries = 4096
const membershipCacheBytes = 8 << 20

func membershipInputStamp(s Settings) string {
	raw, _ := json.Marshal([]any{s.ChatBindings, s.ChatTransfers, s.ChatTransferHistory, s.BusSessions, s.SessionProviders, s.ListedChats})
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func newLogicalMembershipIndex(s Settings) *logicalMembershipIndex {
	idx := &logicalMembershipIndex{known: map[string]bool{}, results: map[string]logicalMembershipResult{}}
	add := func(id string) {
		if id != "" && !idx.known[id] && len(idx.known) < membershipCacheEntries && idx.bytes+len(id)+128 <= membershipCacheBytes {
			idx.known[id] = true
			idx.bytes += len(id) + 128
		}
	}
	for id := range s.ListedChats {
		add(id)
	}
	for id := range s.SessionProviders {
		add(id)
	}
	for id := range s.BusSessions {
		add(id)
	}
	for source, target := range s.ChatBindings {
		add(source)
		add(target)
	}
	for source, tr := range s.ChatTransfers {
		add(source)
		add(tr.Source)
		add(tr.Target)
	}
	for _, tr := range s.ChatTransferHistory {
		add(tr.Source)
		add(tr.Target)
	}
	return idx
}
func detachedMembership(v LogicalChatMembers) LogicalChatMembers {
	if v.Members != nil {
		v.Members = append([]LogicalChatMember{}, v.Members...)
	}
	if v.UnresolvedAllocations != nil {
		v.UnresolvedAllocations = append([]LogicalChatAllocation{}, v.UnresolvedAllocations...)
	}
	if v.SeparateRecipients != nil {
		v.SeparateRecipients = append([]LogicalChatRelation{}, v.SeparateRecipients...)
	}
	return v
}
func membershipRetainedBytes(v LogicalChatMembers) int {
	size := 1024 + len(v.ChatID) + len(v.Generation) + len(v.Head)
	for _, m := range v.Members {
		size += 256 + len(m.SessionID) + len(m.Provider) + len(m.NativeID) + len(m.State) + len(m.AttemptID)
	}
	for _, a := range v.UnresolvedAllocations {
		size += 256 + len(a.AttemptID) + len(a.Source) + len(a.Provider) + len(a.State) + len(a.Status) + len(a.Reason)
	}
	for _, r := range v.SeparateRecipients {
		size += 256 + len(r.ChatID) + len(r.SessionID) + len(r.RecipientID) + len(r.State) + len(r.Kind)
	}
	return size
}
func (idx *logicalMembershipIndex) resolve(s Settings, reference string) (LogicalChatMembers, error) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if !idx.known[reference] {
		return importLogicalChatMembersFromSettings(s, reference)
	}
	if result, ok := idx.results[reference]; ok {
		return detachedMembership(result.value), result.err
	}
	idx.computations++
	result, err := importLogicalChatMembersFromSettings(s, reference)
	size := membershipRetainedBytes(result) + len(reference)
	if err != nil {
		size += len(err.Error())
	}
	if idx.bytes+size <= membershipCacheBytes {
		idx.results[reference] = logicalMembershipResult{result, err}
		idx.bytes += size
	}
	return detachedMembership(result), err
}

// The caller holds App.mu, tying this immutable index to the cloned settings.
func (a *App) membershipForSnapshotLocked() *logicalMembershipIndex {
	if a.membershipIndex == nil {
		a.membershipStamp = membershipInputStamp(a.settings)
		a.membershipIndex = newLogicalMembershipIndex(a.settings)
	}
	return a.membershipIndex
}
func (a *App) publishMembershipInputsLocked(updated Settings) {
	if a.membershipIndex == nil {
		return
	}
	stamp := membershipInputStamp(updated)
	if stamp != a.membershipStamp {
		a.membershipStamp = stamp
		a.membershipIndex = nil
	}
}
