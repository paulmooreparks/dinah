package main

import (
	"context"
	"testing"
	"time"

	"studio/internal/judge"
)

// A player is any configured provider's model, asked as a judgement call is
// but by name, and its call is kept in no judgement record. The test's
// provider is the stand-in local model server judgementApp starts; no real
// provider is started.
func TestAPlayerIsAskedByProviderAndModel(t *testing.T) {
	a, _, failing := judgementApp(t)
	p := a.players()
	ctx := context.Background()
	models, err := p.Models(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range models {
		if m.Provider == "ollama" && m.Model == "tiny:4b" {
			found = m.Local && m.Unit == "tokens"
		}
	}
	if !found {
		t.Fatalf("the stand-in model is not listed as a local player counted in tokens: %+v", models)
	}

	resp, err := p.Ask(ctx, "ollama", "tiny:4b", judge.Request{System: "Invented rules.", Input: `{"hand":"invented"}`, JSON: true, MaxTokens: 600})
	if err != nil || resp.Text != "Judged line" || resp.Provider != "ollama" || resp.Model != "tiny:4b" {
		t.Fatalf("the player answered %+v %v", resp, err)
	}
	if resp.Cost.Unknown || resp.Cost.Unit != "tokens" || resp.Cost.In != 12 || resp.Cost.Out != 3 {
		t.Fatalf("the player's cost is %+v", resp.Cost)
	}
	if rows, _ := a.JudgementRecords(JudgementFilter{}); len(rows.Records) != 0 {
		t.Fatalf("a player call was kept as a judgement: %+v", rows.Records)
	}

	// A failed call still says which provider and model it went to.
	failing.Store(true)
	resp, err = p.Ask(ctx, "ollama", "tiny:4b", judge.Request{System: "Invented rules.", Input: "{}"})
	if err == nil || resp.Provider != "ollama" || resp.Model != "tiny:4b" {
		t.Fatalf("a failed call gave %+v %v", resp, err)
	}

	// A provider that cannot answer is refused, and an ended call returns at once.
	if _, err := p.Ask(ctx, "invented-provider", "x", judge.Request{}); err == nil {
		t.Fatal("an unknown provider was asked")
	}
	ended, cancel := context.WithCancel(ctx)
	cancel()
	start := time.Now()
	if _, err := p.Ask(ended, "ollama", "tiny:4b", judge.Request{System: "Invented rules.", Input: "{}"}); err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("an ended call did not return at once: %v after %v", err, time.Since(start))
	}
}
