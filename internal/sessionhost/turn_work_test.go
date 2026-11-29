package sessionhost

import (
	"testing"
	"time"
)

func TestTurnIOCloseJoinsHostWorkAndRefusesNewWork(t *testing.T) {
	io := NewTurnIO(TurnHost{})
	entered, release := make(chan struct{}), make(chan struct{})
	if !io.StartWork(func() { close(entered); <-release }) {
		t.Fatal("work refused before closing")
	}
	<-entered
	if io.Close(time.Millisecond) {
		t.Fatal("Close returned while owned host work was running")
	}
	if io.StartWork(func() { t.Error("work started after close") }) {
		t.Fatal("work admitted after close")
	}
	close(release)
	if !io.Close(time.Second) {
		t.Fatal("Close did not join released host work")
	}
}
