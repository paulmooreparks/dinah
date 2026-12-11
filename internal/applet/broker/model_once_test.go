package broker

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/applet"
)

func TestPaneModelOnceRetainsReplayWhileOrdinaryReadsPoll(t *testing.T) {
	for _, row := range []struct {
		name, effect, replay string
		caps                 []string
		recorded             bool
	}{
		{"model-read", "read", "once", []string{"models.ask"}, true},
		{"model-network", "network", "once", []string{"models.ask", "data.private"}, true},
		{"data-read", "read", "pure", []string{"data.private"}, false},
		{"ordinary-read", "read", "once", []string{"workspace.read"}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			var calls atomic.Int32
			ref := "test.cards/fixture@1"
			schema := json.RawMessage(`{"type":"object"}`)
			r, err := applet.New(applet.Bundle{
				Manifest: applet.Manifest{ID: "test.cards", Version: "0.1.0", APIVersion: 1, Title: "Cards fixture", Actions: []applet.Action{{Ref: ref, Title: "Fixture", Replay: row.replay, Effect: row.effect, Capabilities: row.caps, InputSchema: schema, OutputSchema: schema}}},
				Handlers: map[string]applet.Handler{ref: func(context.Context, string) (applet.Result, error) {
					calls.Add(1)
					return applet.Result{OutputJSON: `{"fixture":true}`}, nil
				}},
				Sources: map[string][]byte{"fixture": []byte("inert fixture")},
			})
			if err != nil {
				t.Fatal(err)
			}
			b := &Broker{Registry: r, State: t.TempDir()}
			ws := t.TempDir()
			id, err := NewID()
			if err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(time.Minute).UTC()
			invoke := func(id string) {
				out, err := b.Run(t.Context(), ws, "applet", "extension:test.cards", id, ref, "{}", "", deadline)
				if err != nil || out != `{"fixture":true}` {
					t.Fatalf("result %q %v", out, err)
				}
			}
			invoke(id)
			invoke(id)
			want := int32(2)
			if row.recorded {
				want = 1
			}
			if calls.Load() != want {
				t.Fatalf("same request executed %d times; want %d", calls.Load(), want)
			}
			v, err := b.Read(ws, id)
			if row.recorded {
				if err != nil || v.Status != "done" || v.OutputJSON != `{"fixture":true}` {
					t.Fatalf("missing recorded outcome: %+v %v", v, err)
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("ordinary pane read created record: %v", err)
			}
			other, err := NewID()
			if err != nil {
				t.Fatal(err)
			}
			invoke(other)
			if calls.Load() != want+1 {
				t.Fatal("distinct request failed to execute")
			}
		})
	}
}
