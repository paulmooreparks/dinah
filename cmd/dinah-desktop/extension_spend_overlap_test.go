package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestOverlappingFirstSpendWaitsForItsOwnNotice(t *testing.T) {
	a, _ := providerTestApp(t)
	started, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var notices, early, entries, other atomic.Int32
	a.sink = func(name string, data any) {
		if name != "extension:first-spend" {
			return
		}
		id := data.(map[string]string)["id"]
		if id == "invented.cards" {
			close(started)
			<-release
			notices.Add(1)
		} else if id == "invented.other" {
			other.Add(1)
		}
	}
	ask := func(done chan struct{}) {
		a.extensionSpend(context.Background(), "invented.cards", "ollama")
		if notices.Load() == 0 {
			early.Add(1)
		}
		entries.Add(1)
		close(done)
	}
	first, second := make(chan struct{}), make(chan struct{})
	go ask(first)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first notice did not enter dispatch")
	}
	go ask(second)
	otherDone := make(chan struct{})
	go func() { a.extensionSpend(context.Background(), "invented.other", "ollama"); close(otherDone) }()
	select {
	case <-otherDone:
	case <-time.After(5 * time.Second):
		t.Fatal("unrelated extension waited")
	}
	select {
	case <-second:
		t.Fatal("second went ahead of notice")
	case <-time.After(25 * time.Millisecond):
	}
	close(release)
	for _, done := range []chan struct{}{first, second} {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("caller remained blocked")
		}
	}
	if notices.Load() != 1 || early.Load() != 0 || entries.Load() != 2 || other.Load() != 1 {
		t.Fatalf("notice=%d early=%d entries=%d other=%d", notices.Load(), early.Load(), entries.Load(), other.Load())
	}
}
