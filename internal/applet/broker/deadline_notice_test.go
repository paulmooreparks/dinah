package broker

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"studio/internal/applet"
)

func TestDeadlineNoticeSurvivesBothExpiryOwners(t *testing.T) {
	for _, readerFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "handler", true: "reader"}[readerFirst], func(t *testing.T) {
			entered, expired, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
			schema := json.RawMessage(`{"type":"object"}`)
			r, err := applet.New(applet.Bundle{Manifest: applet.Manifest{ID: "test.deadline", Version: "1.0.0", APIVersion: 1, Title: "Deadline", Actions: []applet.Action{{Ref: "test.deadline/ask@1", Title: "Ask", Replay: "pure", InputSchema: schema, OutputSchema: schema}}}, Handlers: map[string]applet.Handler{"test.deadline/ask@1": func(ctx context.Context, _ string) (applet.Result, error) {
				applet.SetDeadlineNotice(ctx, func() string { return "The target is still working." })
				close(entered)
				<-ctx.Done()
				close(expired)
				if readerFirst {
					<-release
				}
				return applet.Result{}, ctx.Err()
			}}, Sources: map[string][]byte{"test": []byte("deadline")}})
			if err != nil {
				t.Fatal(err)
			}
			b := &Broker{Registry: r, State: t.TempDir()}
			ws := t.TempDir()
			v, err := b.Start(ws, "chat", "caller", "test.deadline/ask@1", "{}", "", time.Now().Add(time.Second))
			if err != nil {
				t.Fatal(err)
			}
			ex := b.running(b.key(ws, v.ID))
			defer func() {
				if readerFirst {
					close(release)
				}
				select {
				case <-ex.done:
				case <-time.After(5 * time.Second):
					t.Error("handler did not join")
				}
			}()
			<-entered
			<-expired
			if !readerFirst {
				<-ex.done
			}
			got, err := b.Get(ws, "chat", "caller", v.ID)
			if err != nil || got.Status != "timeout" || got.Text != "The target is still working." {
				t.Fatalf("deadline report: %+v %v", got, err)
			}
			saved, err := (&Broker{Registry: r, State: b.State}).Read(ws, v.ID)
			if err != nil || saved.Text != got.Text {
				t.Fatalf("saved report: %+v %v", saved, err)
			}
		})
	}
}
