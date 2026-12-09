package main

import (
	"context"
	"testing"
)

// The person is told once in a run, for each extension, that it is about to
// spend their model usage, and not again for an extension they asked not to
// be told about.
func TestTheFirstSpendOfEachExtensionIsToldOnce(t *testing.T) {
	a, _ := providerTestApp(t)
	var told []map[string]string
	a.sink = func(name string, data any) {
		if name == "extension:first-spend" {
			told = append(told, data.(map[string]string))
		}
	}
	ctx := context.Background()
	a.extensionSpend(ctx, "invented.cards", "codex")
	a.extensionSpend(ctx, "invented.cards", "claude")
	a.extensionSpend(ctx, "invented.dice", "codex")
	if len(told) != 2 || told[0]["id"] != "invented.cards" || told[0]["provider"] != "Codex" || told[1]["id"] != "invented.dice" {
		t.Fatalf("the person was told %v", told)
	}
	if err := a.SetExtensionSpendNotice("invented.quiet", false); err != nil {
		t.Fatal(err)
	}
	a.extensionSpend(ctx, "invented.quiet", "codex")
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
