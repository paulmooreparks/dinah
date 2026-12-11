package main

import (
	"context"
	"testing"
	"time"

	extension "github.com/paulmooreparks/dinah-extension-go"
)

// An extension's host.models and host.ask reach the window's players port: the
// stand-in local model is listed and answers with its cost, a failed call
// still says what it cost, and an action has room for a player's whole
// 120-second turn.
func TestAnExtensionAsksAModelThroughThePlayersPort(t *testing.T) {
	a, _, failing := judgementApp(t)
	ctx := context.Background()
	models, err := a.extensionModels(ctx)
	found := false
	for _, m := range models {
		found = found || (m.Provider == "ollama" && m.Model == "tiny:4b" && m.Local && m.Unit == "tokens")
	}
	if err != nil || !found {
		t.Fatalf("the stand-in model is not offered to extensions: %+v %v", models, err)
	}
	out := a.extensionAsk(ctx, extension.AskInput{Provider: "ollama", Model: "tiny:4b", System: "Invented rules.", Input: "{}"})
	if out.Error != "" || out.Text != "Judged line" || out.Cost.Unit != "tokens" || out.Cost.In != 12 || out.Cost.Out != 3 {
		t.Fatalf("the extension was answered %+v", out)
	}
	failing.Store(true)
	if failed := a.extensionAsk(ctx, extension.AskInput{Provider: "ollama", Model: "tiny:4b", System: "Invented rules.", Input: "{}"}); failed.Error == "" || failed.Provider != "ollama" || failed.Cost.Unit != "" {
		t.Fatalf("a failed call was not reported with its provider: %+v", failed)
	}
	if extensionActionDeadline < 120*time.Second+time.Minute {
		t.Fatalf("an extension action has %v, too little for a 120-second turn", extensionActionDeadline)
	}
}
