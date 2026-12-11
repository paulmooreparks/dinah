package main

import (
	"context"
	"sync"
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
		if name != "page:ask" {
			return
		}
		ask := data.(map[string]any)
		if ask["op"] != "extension-first-spend" {
			return
		}
		id := ask["args"].(map[string]string)["id"]
		if id == "invented.cards" {
			close(started)
			go func() {
				<-release
				notices.Add(1)
				a.AnswerPage(ask["id"].(string), `{"ready":true}`, "")
			}()
		} else if id == "invented.other" {
			other.Add(1)
			a.AnswerPage(ask["id"].(string), `{"ready":true}`, "")
		}
	}
	ask := func(done chan struct{}) {
		if err := a.extensionSpend(context.Background(), "invented.cards", "ollama"); err != nil {
			t.Error(err)
		}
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
	go func() {
		if err := a.extensionSpend(context.Background(), "invented.other", "ollama"); err != nil {
			t.Error(err)
		}
		close(otherDone)
	}()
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

type waitingSpendContext struct {
	context.Context
	once    sync.Once
	waiting chan struct{}
}

func (c *waitingSpendContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.waiting) })
	return c.Context.Done()
}

func TestOverlappingSpendFailureRefusesBothAndAllowsRetry(t *testing.T) {
	a, _ := providerTestApp(t)
	questions := make(chan string, 3)
	a.sink = func(name string, data any) {
		if name == "page:ask" && data.(map[string]any)["op"] == "extension-first-spend" {
			questions <- data.(map[string]any)["id"].(string)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result := make(chan error, 2)
	go func() { result <- a.extensionSpend(ctx, "invented.cards", "ollama") }()
	var firstID string
	select {
	case firstID = <-questions:
	case <-ctx.Done():
		t.Fatal("no first question")
	}
	waiter := &waitingSpendContext{Context: ctx, waiting: make(chan struct{})}
	go func() { result <- a.extensionSpend(waiter, "invented.cards", "ollama") }()
	select {
	case <-waiter.waiting:
	case <-ctx.Done():
		t.Fatal("second caller did not join")
	}
	a.AnswerPage(firstID, "", "invented page failure")
	for range 2 {
		select {
		case err := <-result:
			if err == nil || err.Error() != "invented page failure" {
				t.Fatalf("shared failure: %v", err)
			}
		case <-ctx.Done():
			t.Fatal("caller did not return")
		}
	}
	if len(questions) != 0 || len(a.PendingPageAsks()) != 0 {
		t.Fatal("failed attempt left a pending question")
	}
	go func() { result <- a.extensionSpend(ctx, "invented.cards", "ollama") }()
	select {
	case id := <-questions:
		if id == firstID {
			t.Fatal("question ID reused")
		}
		a.AnswerPage(id, `{"ready":true}`, "")
	case <-ctx.Done():
		t.Fatal("retry did not ask")
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("retry did not return")
	}
}
