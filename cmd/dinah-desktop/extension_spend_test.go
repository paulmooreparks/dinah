package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

// The person is told once in a run, for each extension, that it is about to
// spend their model usage, and not again for an extension they asked not to
// be told about.
func TestTheFirstSpendOfEachExtensionIsToldOnce(t *testing.T) {
	a, _ := providerTestApp(t)
	var told []map[string]string
	a.sink = func(name string, data any) {
		if name == "page:ask" {
			ask := data.(map[string]any)
			if ask["op"] == "extension-first-spend" {
				told = append(told, ask["args"].(map[string]string))
				a.AnswerPage(ask["id"].(string), `{"ready":true}`, "")
			}
		}
	}
	ctx := context.Background()
	for _, id := range []string{"invented.cards", "invented.cards", "invented.dice"} {
		if err := a.extensionSpend(ctx, id, "codex"); err != nil {
			t.Fatal(err)
		}
	}
	if len(told) != 2 || told[0]["id"] != "invented.cards" || told[0]["provider"] != "Codex" || told[1]["id"] != "invented.dice" {
		t.Fatalf("the person was told %v", told)
	}
	if err := a.SetExtensionSpendNotice("invented.quiet", false); err != nil {
		t.Fatal(err)
	}
	if err := a.extensionSpend(ctx, "invented.quiet", "codex"); err != nil {
		t.Fatal(err)
	}
	if len(told) != 2 {
		t.Fatalf("an extension the person silenced was told: %v", told)
	}
	if err := a.SetExtensionSpendNotice("invented.quiet", true); err != nil {
		t.Fatal(err)
	}
	if a.settings.QuietSpendExtensions == nil || len(a.settings.QuietSpendExtensions) != 0 {
		t.Fatalf("showing it again left %v", a.settings.QuietSpendExtensions)
	}
}

func TestFirstSpendFailureCanBeRetried(t *testing.T) {
	for _, mode := range []string{"page-error", "invalid-ack", "cancelled", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			a, _ := providerTestApp(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "timeout" {
				ctx, cancel = context.WithTimeout(t.Context(), 100*time.Millisecond)
				defer cancel()
			}
			var firstID string
			count := 0
			a.sink = func(name string, data any) {
				if name != "page:ask" {
					return
				}
				ask := data.(map[string]any)
				if ask["op"] != "extension-first-spend" {
					return
				}
				id := ask["id"].(string)
				count++
				if count == 1 {
					firstID = id
					switch mode {
					case "page-error":
						a.AnswerPage(id, "", "invented page failure")
					case "invalid-ack":
						a.AnswerPage(id, `{}`, "")
					case "cancelled":
						cancel()
					}
					return
				}
				if id == firstID {
					t.Error("retry reused failed question")
				}
				a.AnswerPage(firstID, `{"ready":true}`, "")
				a.AnswerPage(id, `{"ready":true}`, "")
			}
			err := a.extensionSpend(ctx, "invented.cards", "ollama")
			if err == nil || count != 1 || len(a.PendingPageAsks()) != 0 {
				t.Fatalf("failed notice: count %d, err %v", count, err)
			}
			if mode == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if mode == "timeout" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
			if err := a.extensionSpend(t.Context(), "invented.cards", "ollama"); err != nil {
				t.Fatal(err)
			}
			if err := a.extensionSpend(t.Context(), "invented.cards", "ollama"); err != nil || count != 2 {
				t.Fatalf("retry count %d, err %v", count, err)
			}
		})
	}
}
