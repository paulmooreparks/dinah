package foundation

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestChatAdmissionValidatesBeforeRegistration(t *testing.T) {
	s, c, _, _ := switchFixture(t)
	called := false
	register := func(Chat) error { called = true; return nil }
	for _, mismatch := range []struct {
		session    string
		generation int64
	}{{"stale", c.Generation}, {c.ActiveSessionID, c.Generation + 1}} {
		if err := s.WithChatAdmission(t.Context(), c.ID, mismatch.session, mismatch.generation, register); !errors.Is(err, ErrSwitchChanged) || called {
			t.Fatal("stale admission reached registration", err)
		}
	}
	if err := s.WithChatAdmission(t.Context(), c.ID, c.ActiveSessionID, c.Generation, register); err != nil || !called {
		t.Fatal(err)
	}
}

func TestDeleteLifecycleChecksAndFailurePreservation(t *testing.T) {
	s, c, _, _ := switchFixture(t)
	s.db.SetMaxOpenConns(1)
	called := false
	failure := errors.New("invented drain failure")
	drain := func(ctx context.Context) error {
		called = true
		// A capture writer can finish while drain holds the operation serializer.
		_, err := s.AppendMessage(ctx, MessageInput{ChatID: c.ID, SessionID: c.ActiveSessionID, EventID: "drained", Role: "agent", Text: strings.NewReader("captured prefix")})
		if err != nil {
			return err
		}
		return failure
	}
	if err := s.DeleteChatWithLifecycle(t.Context(), c.ID, c.Generation+1, false, drain); !errors.Is(err, ErrSwitchChanged) || called {
		t.Fatal(err)
	}
	if err := s.DeleteChatWithLifecycle(t.Context(), c.ID, c.Generation, true, drain); !errors.Is(err, ErrInvalid) || called {
		t.Fatal(err)
	}
	if err := s.DeleteChatWithLifecycle(t.Context(), c.ID, c.Generation, false, drain); !errors.Is(err, failure) || !called {
		t.Fatal(err)
	}
	if _, err := s.Chat(t.Context(), c.ID); err != nil {
		t.Fatal("failed drain excluded source", err)
	}
	if err := s.beginChatDelete(t.Context(), c.ID, c.Generation); err != nil {
		t.Fatal(err)
	}
	called = false
	if err := s.DeleteChatWithLifecycle(t.Context(), c.ID, c.Generation, false, drain); !errors.Is(err, ErrChatDeleting) || called {
		t.Fatal(err)
	}
	if err := s.DeleteChatWithLifecycle(t.Context(), c.ID, c.Generation, true, func(context.Context) error { return failure }); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if _, err := s.Chat(t.Context(), c.ID); !errors.Is(err, ErrChatDeleting) {
		t.Fatal("retry lost durable exclusion", err)
	}
}

func TestPendingAdmissionRevalidatesAfterDeletionDrain(t *testing.T) {
	s, c, _, _ := switchFixture(t)
	other, err := Open(t.Context(), s.root)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	entered, finish := make(chan struct{}), make(chan struct{})
	deleted := make(chan error, 1)
	go func() {
		deleted <- s.DeleteChatWithLifecycle(t.Context(), c.ID, c.Generation, false, func(context.Context) error { close(entered); <-finish; return nil })
	}()
	<-entered
	admitted := make(chan error, 1)
	called := false
	go func() {
		admitted <- other.WithChatAdmission(t.Context(), c.ID, c.ActiveSessionID, c.Generation, func(Chat) error { called = true; return nil })
	}()
	close(finish)
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	if err := <-admitted; err == nil || called {
		t.Fatal("pending admission survived deletion", err)
	}
}

func TestAdmissionRevalidatesAfterSwitch(t *testing.T) {
	s, c, host, _ := switchFixture(t)
	entered, finish := make(chan struct{}), make(chan struct{})
	host.EndTurn = func(context.Context, Chat, bool) (func(), error) { close(entered); <-finish; return nil, nil }
	switched := make(chan error, 1)
	go func() {
		_, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "target", ExpectedGeneration: c.Generation}, host)
		switched <- err
	}()
	<-entered
	admitted := make(chan error, 1)
	called := false
	go func() {
		admitted <- s.WithChatAdmission(t.Context(), c.ID, c.ActiveSessionID, c.Generation, func(Chat) error { called = true; return nil })
	}()
	close(finish)
	if err := <-switched; err != nil {
		t.Fatal(err)
	}
	if err := <-admitted; !errors.Is(err, ErrSwitchChanged) || called {
		t.Fatal("pending admission survived switch", err)
	}
}

func TestChatAdmissionRegistrationPrecedesDeletionDrain(t *testing.T) {
	s, c, _, _ := switchFixture(t)
	other, err := Open(t.Context(), s.root)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	entered, finish := make(chan struct{}), make(chan struct{})
	registered := false
	admission := make(chan error, 1)
	go func() {
		admission <- s.WithChatAdmission(t.Context(), c.ID, c.ActiveSessionID, c.Generation, func(Chat) error {
			close(entered)
			<-finish
			registered = true
			return nil
		})
	}()
	<-entered
	deleted := make(chan error, 1)
	go func() {
		deleted <- other.DeleteChatWithLifecycle(t.Context(), c.ID, c.Generation, false, func(context.Context) error {
			if !registered {
				return errors.New("drain preceded registration")
			}
			return nil
		})
	}()
	close(finish)
	if err := <-admission; err != nil {
		t.Fatal(err)
	}
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
}
