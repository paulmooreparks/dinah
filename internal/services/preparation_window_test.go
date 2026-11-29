package services

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type preparationOwnerFixture struct {
	events *[]string
	id     string
}

func (o preparationOwnerFixture) CloseAdmission() { *o.events = append(*o.events, "close-"+o.id) }
func (o preparationOwnerFixture) Shutdown(context.Context) error {
	*o.events = append(*o.events, "join-"+o.id)
	return nil
}

type preparationParticipantFixture struct {
	events *[]string
	id     string
}

func (p preparationParticipantFixture) Shutdown(context.Context) error {
	*p.events = append(*p.events, "participant-"+p.id)
	return nil
}

func TestPreparationFactoryFailureRevokesAllOwnersBeforeJoining(t *testing.T) {
	events := []string{}
	for _, name := range []string{"prep-a", "prep-b"} {
		name := name
		RegisterPreparationWindow(name, name, nil, func(PreparationPorts) (Service, Participant, error) {
			if name == "prep-b" {
				return nil, preparationParticipantFixture{&events, name}, errors.New("fixture constructor failure")
			}
			return Object(&counter{}), preparationParticipantFixture{&events, name}, nil
		})
		t.Cleanup(func() {
			mu.Lock()
			delete(preparationWindowFactories, name)
			delete(windowPresentations, name)
			mu.Unlock()
		})
	}
	w, err := NewWindowWithPreparation(nil, nil, func(name string) (PreparationPorts, PreparationOwner, error) {
		return PreparationPorts{}, preparationOwnerFixture{&events, name}, nil
	})
	if err == nil || w != nil {
		t.Fatal("failed construction published a window")
	}
	want := []string{"close-prep-a", "close-prep-b", "join-prep-a", "join-prep-b", "participant-prep-a", "participant-prep-b"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("cleanup order %v", events)
	}
}

func TestPreparationShutdownRevokesBeforeParticipants(t *testing.T) {
	events := []string{}
	name := "prep-normal"
	RegisterPreparationWindow(name, name, nil, func(PreparationPorts) (Service, Participant, error) {
		return Object(&counter{}), preparationParticipantFixture{&events, name}, nil
	})
	t.Cleanup(func() {
		mu.Lock()
		delete(preparationWindowFactories, name)
		delete(windowPresentations, name)
		mu.Unlock()
	})
	w, err := NewWindowWithPreparation(nil, nil, func(got string) (PreparationPorts, PreparationOwner, error) {
		if got != name {
			t.Fatalf("consumer selector %q", got)
		}
		return PreparationPorts{}, preparationOwnerFixture{&events, name}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := w.Lookup(name); !ok {
		t.Fatal("registered service unavailable")
	}
	if err = w.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err = w.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.Lookup(name); ok {
		t.Fatal("closed service remained callable")
	}
	want := []string{"close-" + name, "join-" + name, "participant-" + name}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("shutdown order %v", events)
	}
}

func TestPreparationBinderFailureJoinsPartialOwner(t *testing.T) {
	events := []string{}
	name := "prep-bind-failure"
	RegisterPreparationWindow(name, name, nil, func(PreparationPorts) (Service, Participant, error) {
		t.Fatal("factory called after binding failed")
		return nil, nil, nil
	})
	t.Cleanup(func() {
		mu.Lock()
		delete(preparationWindowFactories, name)
		delete(windowPresentations, name)
		mu.Unlock()
	})
	w, err := NewWindowWithPreparation(nil, nil, func(string) (PreparationPorts, PreparationOwner, error) {
		return PreparationPorts{}, preparationOwnerFixture{&events, name}, errors.New("binding failed")
	})
	if err == nil || w != nil {
		t.Fatal("failed binding published a window")
	}
	if !reflect.DeepEqual(events, []string{"close-" + name, "join-" + name}) {
		t.Fatalf("partial owner leaked: %v", events)
	}
}
