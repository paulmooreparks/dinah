package main

import (
	"context"
	"sort"
	"sync"

	"studio/internal/statefile"
)

const nativeRuntimeOwnerLimit = 256

type nativeRuntimeKey struct{ kind, id string }
type nativeRuntimeOwner struct {
	turn chan struct{}
	file *statefile.File
	refs int
}
type nativeRuntimeOwners struct {
	mu      sync.Mutex
	entries map[nativeRuntimeKey]*nativeRuntimeOwner
	changed chan struct{}
}
type nativeRuntimeLease struct {
	owners  *nativeRuntimeOwners
	keys    []nativeRuntimeKey
	entries []*nativeRuntimeOwner
	held    int
}

// acquire reserves bounded entries under the registry mutex, then waits for
// each file outside that mutex. Waiting holders count toward the references.
// A full registry waits for a slot using the requesting operation's context.
func (m *nativeRuntimeOwners) acquire(ctx context.Context, keys ...nativeRuntimeKey) (*nativeRuntimeLease, error) {
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].kind != keys[j].kind {
			return keys[i].kind == "session"
		}
		return keys[i].id < keys[j].id
	})
	unique := keys[:0]
	for _, k := range keys {
		if len(unique) == 0 || unique[len(unique)-1] != k {
			unique = append(unique, k)
		}
	}
	keys = unique
	var lease *nativeRuntimeLease
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m.mu.Lock()
		if m.entries == nil {
			m.entries = map[nativeRuntimeKey]*nativeRuntimeOwner{}
			m.changed = make(chan struct{})
		}
		needed := 0
		for _, k := range keys {
			if m.entries[k] == nil {
				needed++
			}
		}
		if len(m.entries)+needed <= nativeRuntimeOwnerLimit {
			lease = &nativeRuntimeLease{owners: m, keys: keys, entries: make([]*nativeRuntimeOwner, 0, len(keys))}
			for _, k := range keys {
				e := m.entries[k]
				if e == nil {
					e = &nativeRuntimeOwner{turn: make(chan struct{}, 1), file: statefile.NewFile(nativeRuntimePath(k.kind, k.id))}
					e.turn <- struct{}{}
					m.entries[k] = e
				}
				e.refs++
				lease.entries = append(lease.entries, e)
			}
			m.mu.Unlock()
			break
		}
		changed := m.changed
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-changed:
		}
	}
	for _, e := range lease.entries {
		select {
		case <-ctx.Done():
			lease.release()
			return nil, ctx.Err()
		case <-e.turn:
			lease.held++
		}
	}
	if err := ctx.Err(); err != nil {
		lease.release()
		return nil, err
	}
	return lease, nil
}
func (l *nativeRuntimeLease) file(kind, id string) *statefile.File {
	for i, k := range l.keys {
		if k.kind == kind && k.id == id {
			return l.entries[i].file
		}
	}
	panic("native recovery file was not acquired")
}
func (l *nativeRuntimeLease) release() {
	for i := l.held - 1; i >= 0; i-- {
		l.entries[i].turn <- struct{}{}
	}
	l.owners.mu.Lock()
	defer l.owners.mu.Unlock()
	for i, k := range l.keys {
		e := l.entries[i]
		e.refs--
		if e.refs == 0 {
			delete(l.owners.entries, k)
		}
	}
	close(l.owners.changed)
	l.owners.changed = make(chan struct{})
}
