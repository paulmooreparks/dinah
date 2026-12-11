package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/applet"
	"studio/internal/applet/broker"
	"studio/internal/applet/host"
)

func TestExtensionCallModelReplayKeepsOriginalDeadline(t *testing.T) {
	a, _ := providerTestApp(t)
	ws := t.TempDir()
	a.settings.WorkspaceRecords = []WorkspaceRecord{{ID: "invented", Name: "Invented", ExecutionPath: ws}}
	a.settings.WorkspaceID = "invented"
	schema := json.RawMessage(`{"type":"object"}`)
	var modelCalls, ordinaryCalls atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	modelHandler := func(ctx context.Context, input string) (applet.Result, error) {
		n := modelCalls.Add(1)
		if input == `{"hold":true}` {
			once.Do(func() { close(entered) })
			select {
			case <-release:
			case <-ctx.Done():
				return applet.Result{}, ctx.Err()
			}
		}
		data, _ := json.Marshal(map[string]int32{"call": n})
		return applet.Result{OutputJSON: string(data)}, nil
	}
	makeBundle := func(id string) applet.Bundle {
		specs := []applet.Action{
			{Ref: id + "/models@1", Title: "Models", Capabilities: []string{"models.ask"}, Replay: "once", Effect: "read", InputSchema: schema, OutputSchema: schema},
			{Ref: id + "/alternate@1", Title: "Alternate", Capabilities: []string{"models.ask"}, Replay: "once", Effect: "read", InputSchema: schema, OutputSchema: schema},
			{Ref: id + "/poll@1", Title: "Poll", Capabilities: []string{"settings.read"}, Replay: "pure", Effect: "read", InputSchema: schema, OutputSchema: schema},
		}
		return applet.Bundle{Manifest: applet.Manifest{ID: id, Version: "0.1.0", Title: id, APIVersion: 1, Actions: specs}, Sources: map[string][]byte{"fixture": []byte("invented")}, Handlers: map[string]applet.Handler{
			id + "/models@1": modelHandler, id + "/alternate@1": modelHandler, id + "/poll@1": func(context.Context, string) (applet.Result, error) {
				ordinaryCalls.Add(1)
				return applet.Result{OutputJSON: "{}"}, nil
			},
		}}
	}
	a.appletHost = host.New(host.Options{
		State: configDir(), Revision: func() string { return "fixture" },
		Builtins: func() ([]applet.Bundle, error) {
			return []applet.Bundle{makeBundle("test.cards"), makeBundle("test.other")}, nil
		},
		Extensions: func() ([]applet.Bundle, error) { return nil, nil },
		Emit:       func(string, any) {}, Consent: a.appletConsent,
	})
	t.Cleanup(func() { a.appletHost.Close() })
	b, err := a.appletHost.Broker()
	if err != nil {
		t.Fatal(err)
	}
	call := func(id, action, request, input string) (string, error) {
		out, err := a.ExtensionCall(id, action, "invented", input, request)
		return string(out), err
	}
	newID := func() string {
		id, err := newAppletID()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	id := newID()
	first, err := call("test.cards", "models", id, "{}")
	if err != nil {
		t.Fatal(err)
	}
	record, err := b.Read(ws, id)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := call("test.cards", "models", id, "{}")
	if err != nil || replay != first || modelCalls.Load() != 1 {
		t.Fatalf("sequential replay %q %v calls=%d", replay, err, modelCalls.Load())
	}
	after, err := b.Read(ws, id)
	if err != nil || !after.Deadline.Equal(record.Deadline) {
		t.Fatal("replay changed original deadline")
	}
	for _, bad := range []struct{ owner, action, input string }{
		{"test.cards", "models", `{"different":true}`}, {"test.cards", "alternate", "{}"}, {"test.other", "models", "{}"}, {"test.cards", "poll", "{}"},
	} {
		if _, err := call(bad.owner, bad.action, id, bad.input); !errors.Is(err, broker.ErrRecovery) {
			t.Fatalf("conflicting request %v: %v", bad, err)
		}
	}
	if _, err := b.RunExtensionPane(t.Context(), ws, "test.cards", id, "test.cards/models@1", "{}", "wrong-digest", time.Now().Add(time.Minute)); !errors.Is(err, broker.ErrRecovery) {
		t.Fatalf("digest conflict %v", err)
	}
	type answer struct {
		text string
		err  error
	}
	overlap := newID()
	one, two := make(chan answer, 1), make(chan answer, 1)
	go func() { v, e := call("test.cards", "models", overlap, `{"hold":true}`); one <- answer{v, e} }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first model handler not entered")
	}
	initial, err := b.Read(ws, overlap)
	if err != nil {
		t.Fatal(err)
	}
	secondStarted := make(chan struct{})
	go func() {
		close(secondStarted)
		v, e := call("test.cards", "models", overlap, `{"hold":true}`)
		two <- answer{v, e}
	}()
	<-secondStarted
	select {
	case got := <-two:
		t.Fatalf("overlapping duplicate returned before original: %+v", got)
	case <-time.After(40 * time.Millisecond):
	}
	close(release)
	for _, ch := range []chan answer{one, two} {
		select {
		case got := <-ch:
			if got.err != nil || got.text != `{"call":2}` {
				t.Fatalf("overlap result %+v", got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("overlap did not finish")
		}
	}
	final, err := b.Read(ws, overlap)
	if err != nil || !initial.Deadline.Equal(final.Deadline) || modelCalls.Load() != 2 {
		t.Fatal("overlap replay changed deadline or executed twice")
	}
	if _, err := call("test.cards", "models", newID(), "{}"); err != nil || modelCalls.Load() != 3 {
		t.Fatal("distinct request did not execute", err)
	}
	poll := newID()
	for range 2 {
		if _, err := call("test.cards", "poll", poll, "{}"); err != nil {
			t.Fatal(err)
		}
	}
	if ordinaryCalls.Load() != 2 {
		t.Fatal("ordinary polling became recorded replay")
	}
}
