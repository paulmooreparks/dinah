package workspaces

import (
	"context"
	"encoding/json"
	"testing"
)

func init() {
	RegisterSourceKind("preparation-projection-test", SourceKind{
		Read:  func(s ExportSource) (ExportSource, error) { return s, nil },
		Check: func(context.Context, ExportSource) string { panic("inventory must not check access") },
	})
}

func TestTemplateSourceProjectionOmitsRuntimeIdentityAndOwnsFields(t *testing.T) {
	source := Source{ID: "private-registry-id", MountAlias: "private-mount", Kind: "preparation-projection-test", Name: "Invented source", Extra: map[string]json.RawMessage{"site": json.RawMessage(`"https://example.test"`), "connection": json.RawMessage(`"work"`)}}
	got, err := ProjectTemplateSource(source, "source1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "source1" || got.Connection != "work" || string(got.Locator["site"]) != `"https://example.test"` {
		t.Fatalf("projection: %+v", got)
	}
	for i := range source.Extra["site"] {
		source.Extra["site"][i] = 0
	}
	if string(got.Locator["site"]) != `"https://example.test"` {
		t.Fatal("projection shares mutable source data")
	}
}

func TestTemplateSourceProjectionRefusesLocalUnknownAndPrivateFields(t *testing.T) {
	for _, source := range []Source{
		{Kind: LocalFolder, Path: `C:\private`},
		{Kind: "unregistered-preparation-kind"},
		{Kind: "preparation-projection-test", Name: "Invented", Extra: map[string]json.RawMessage{"token": json.RawMessage(`"secret"`)}},
		{Kind: "preparation-projection-test", Name: "Invented", Extra: map[string]json.RawMessage{"path": json.RawMessage(`"C:\\private"`)}},
		{Kind: "preparation-projection-test", Name: "Invented", Extra: map[string]json.RawMessage{"instructions": json.RawMessage(`"private instruction text"`)}},
	} {
		if _, err := ProjectTemplateSource(source, "source1"); err == nil {
			t.Fatalf("unsafe source projected: %s", source.Kind)
		}
	}
}
