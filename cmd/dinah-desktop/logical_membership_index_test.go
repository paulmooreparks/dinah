package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"studio/internal/sessionhost"
	"sync"
	"testing"
)

func TestMembershipIndexSharesImmutableResultsAndInvalidates(t *testing.T) {
	a, _ := providerTestApp(t)
	ws := t.TempDir()
	seedOrgChartFixture(t, a, ws)
	if _, err := a.OrgChart(); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	index := a.membershipIndex
	a.mu.Unlock()
	if index == nil {
		t.Fatal("no shared membership index")
	}
	index.mu.Lock()
	before := index.computations
	index.mu.Unlock()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.OrgChart(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	index.mu.Lock()
	after := index.computations
	index.mu.Unlock()
	if before != after {
		t.Fatalf("warm reads rebuilt membership: %d to %d", before, after)
	}
	a.mu.Lock()
	saved, err := a.settings.clone()
	if err == nil {
		saved.logicalMembership = index
	}
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	first, err := logicalChatMembersFromSettings(saved, "codex:old")
	if err != nil {
		t.Fatal(err)
	}
	want := first.Members[0].SessionID
	first.Members[0].SessionID = "changed outside cache"
	second, err := logicalChatMembersFromSettings(saved, "codex:old")
	if err != nil || second.Members[0].SessionID != want {
		t.Fatal("shared mutable cache result", err)
	}
	if err := a.updateSettings(func(s *Settings) error { s.SessionTitles["claude:head"] = "Renamed"; return nil }); err != nil {
		t.Fatal(err)
	}
	// Titles are projected outside membership and do not change its input.
	a.mu.Lock()
	same := a.membershipIndex == index
	a.mu.Unlock()
	if !same {
		t.Fatal("display title rebuilt membership")
	}
	displayed, err := a.SavedChats()
	if err != nil {
		t.Fatal(err)
	}
	renamed := false
	for _, row := range displayed.Chats {
		if row.ID == "claude:head" && row.Title == "Renamed" {
			renamed = true
		}
	}
	if !renamed {
		t.Fatal("cached members concealed fresh display title")
	}
	if err := a.updateSettings(func(s *Settings) error { s.ChatBindings = map[string]string{}; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SavedChats(); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	changed := a.membershipIndex != index
	a.mu.Unlock()
	if !changed {
		t.Fatal("ownership publication reused old index")
	}
	plain := saved
	plain.logicalMembership = nil
	cached, e1 := logicalChatMembersFromSettings(saved, "codex:old")
	uncached, e2 := logicalChatMembersFromSettings(plain, "codex:old")
	if !reflect.DeepEqual(cached, uncached) || (e1 == nil) != (e2 == nil) {
		t.Fatal("cached membership differs from legacy importer")
	}
}

func TestMembershipIndexInputBoundaryAndUnknownReferences(t *testing.T) {
	base := Settings{SessionProviders: map[string]string{"codex:one": "codex"}, ListedChats: map[string]listedChat{"codex:one": {Provider: "codex", Freshness: "fresh"}}}
	mutations := map[string]func(*Settings){
		"bindings": func(s *Settings) { s.ChatBindings = map[string]string{"codex:one": "codex:two"} },
		"transfers": func(s *Settings) {
			s.ChatTransfers = map[string]chatTransfer{"codex:one": {Source: "codex:one", Target: "codex:two", Stage: "allocated"}}
		},
		"history": func(s *Settings) {
			s.ChatTransferHistory = []chatTransfer{{Source: "codex:one", Target: "codex:two", Stage: "committed"}}
		},
		"bus":       func(s *Settings) { s.BusSessions = map[string]string{"codex:one": "recipient"} },
		"providers": func(s *Settings) { s.SessionProviders["codex:two"] = "codex" },
		"listed freshness": func(s *Settings) {
			row := s.ListedChats["codex:one"]
			row.Freshness = "stale"
			s.ListedChats["codex:one"] = row
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			s, err := base.clone()
			if err != nil {
				t.Fatal(err)
			}
			mutate(&s)
			if membershipInputStamp(s) == membershipInputStamp(base) {
				t.Fatal("input did not invalidate")
			}
			idx := newLogicalMembershipIndex(s)
			s.logicalMembership = idx
			got, e1 := logicalChatMembersFromSettings(s, "codex:one")
			want, e2 := importLogicalChatMembersFromSettings(s, "codex:one")
			if !reflect.DeepEqual(got, want) || (e1 == nil) != (e2 == nil) {
				t.Fatal("cached import differs")
			}
		})
	}
	idx := newLogicalMembershipIndex(base)
	display, _ := base.clone()
	display.SessionTitles = map[string]string{"codex:one": "Renamed"}
	display.SessionOptions = map[string]map[string]json.RawMessage{"codex:one": {"model": json.RawMessage(`"invented"`)}}
	display.logicalEvidence = map[string]sessionhost.TranscriptHead{"codex:one": {}}
	if membershipInputStamp(display) != membershipInputStamp(base) {
		t.Fatal("display or header evidence invalidated pure membership")
	}
	for i := 0; i < 128; i++ {
		if _, err := idx.resolve(base, fmt.Sprintf("codex:unknown-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if len(idx.results) != 0 {
		t.Fatal("unknown singleton results retained", len(idx.results))
	}
	large := Settings{SessionProviders: map[string]string{}}
	for i := 0; i < membershipCacheEntries+20; i++ {
		large.SessionProviders[fmt.Sprintf("codex:%d", i)] = "codex"
	}
	bounded := newLogicalMembershipIndex(large)
	if len(bounded.known) > membershipCacheEntries || bounded.bytes > membershipCacheBytes {
		t.Fatal("unbounded index")
	}
}
