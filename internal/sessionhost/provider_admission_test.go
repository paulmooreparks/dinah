package sessionhost

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestProviderRegistrationWaitsOutsideRunnerCount(t *testing.T) {
	runner, chat := turnFixture()
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	failure := errors.New("attachment was deleted before registration")
	runner.host.RegisterProviderRun = func(*Conversation, func() bool) (bool, error) {
		close(entered)
		<-release
		return false, failure
	}
	called := false
	runner.host.RecordPrompt = func(*Conversation, *Prompt) { called = true }
	p := chat.WithReply(context.Background(), NewPrompt("Invented pending input", nil))
	go func() { defer close(done); runner.Run(chat, &p) }()
	<-entered
	if err := chat.WaitProviderRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	close(release)
	<-done
	_, end, complete := p.Wait(context.Background())
	if called || !complete || !errors.Is(end.Err, failure) || chat.Working() || chat.QueueCount() != 0 {
		t.Fatal("rejected admission ran, persisted a queue, or failed to settle its question", called, complete, end.Err)
	}
}

func TestProviderRegistrationWorkerIsOwnedByClose(t *testing.T) {
	runner, chat := turnFixture()
	entered, release := make(chan struct{}), make(chan struct{})
	runner.host.RegisterProviderRun = func(_ *Conversation, register func() bool) (bool, error) {
		close(entered)
		<-release
		return register(), nil
	}
	p := NewPrompt("Invented pending registration", nil)
	runner.start(chat, &p)
	<-entered
	if runner.Close(time.Millisecond) {
		close(release)
		t.Fatal("Close missed pending registration")
	}
	close(release)
	if !runner.Close(5 * time.Second) {
		t.Fatal("owned registration worker did not finish")
	}
	// A closed host must reject work before consulting a conversation.
	runner.start(nil, nil)
}

func TestProviderCompletionDoesNotReenterAdmission(t *testing.T) {
	runner, chat := turnFixture()
	var operation sync.Mutex
	registered, finishCommit, committing, done := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	runner.host.RegisterProviderRun = func(_ *Conversation, register func() bool) (bool, error) {
		operation.Lock()
		defer operation.Unlock()
		ok := register()
		close(registered)
		return ok, nil
	}
	runner.host.CommitTurn = func(*Conversation, map[string]any) *LoggedEvent {
		close(committing)
		<-finishCommit
		return nil
	}
	p := NewPrompt("Invented admitted input", nil)
	go func() { defer close(done); runner.Run(chat, &p) }()
	<-registered
	<-committing
	operation.Lock()
	defer operation.Unlock()
	chat.SetSwitching(true)
	close(finishCommit)
	if err := chat.WaitProviderRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	<-done
}
