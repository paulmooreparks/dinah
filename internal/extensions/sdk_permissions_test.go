package extensions

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	extension "github.com/paulmooreparks/dinah-extension-go"
	"studio/internal/applet"
)

// The signed manager translation and complete registry must accept the SDK's
// model/data capabilities without changing the action's grant or effect.
func TestSignedModelDataBundlesReachAppletRegistry(t *testing.T) {
	m := New(t.TempDir(), Hooks{})
	defer m.Close()
	schema := json.RawMessage(`{"type":"object"}`)
	capModel := extension.PermissionModelsAsk
	capData := extension.PermissionDataPrivate
	specs := []extension.Action{
		{Name: "models", Title: "Models", Permissions: []string{capModel}, Replay: "once", Effect: extension.EffectRead},
		{Name: "tables", Title: "Tables", Permissions: []string{capData}, Replay: "pure", Effect: extension.EffectRead},
		{Name: "advance", Title: "Advance", Permissions: []string{capModel, capData}, Replay: "once", Effect: extension.EffectNetwork},
		{Name: "legacy", Title: "Legacy", Permissions: []string{capModel}, Replay: "once"},
		{Name: "local-data", Title: "Local data", Permissions: []string{capData}, Replay: "once", Effect: extension.EffectLocal},
	}
	for i := range specs {
		specs[i].InputSchema = schema
		specs[i].OutputSchema = schema
	}
	for _, id := range []string{"test.cards-a", "test.cards-b", "test.cards-c"} {
		manifest := helperManifest()
		manifest.ID = id
		manifest.Permissions = []string{capModel, capData}
		manifest.Actions = specs
		installFixture(t, m, manifest)
	}
	bundles, err := m.Bundles()
	if err != nil || len(bundles) != 3 {
		t.Fatalf("bundle assembly: count=%d error=%v", len(bundles), err)
	}
	unrelated := applet.Bundle{
		Manifest: applet.Manifest{ID: "test.unrelated", Version: "0.1.0", Title: "Unrelated", APIVersion: 1, Actions: []applet.Action{{Ref: "test.unrelated/read@1", Title: "Read", Replay: "pure", Capabilities: []string{"settings.read"}, InputSchema: schema, OutputSchema: schema}}},
		Handlers: map[string]applet.Handler{"test.unrelated/read@1": func(_ context.Context, _ string) (applet.Result, error) { return applet.Result{OutputJSON: "{}"}, nil }},
		Sources:  map[string][]byte{"fixture": []byte("invented test")},
	}
	registry, err := applet.New(append([]applet.Bundle{unrelated}, bundles...)...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = registry.Execute(t.Context(), "test.unrelated/read@1", "{}"); err != nil {
		t.Fatal(err)
	}
	for _, b := range bundles {
		for _, spec := range specs {
			act, err := registry.Describe(b.Manifest.ID + "/" + spec.Name + "@1")
			if err != nil || act.Effect != spec.Effect || act.Replay != spec.Replay || !slices.Equal(act.Capabilities, spec.Permissions) {
				t.Fatalf("signed declaration changed for %s: %+v %v", spec.Name, act, err)
			}
			want := spec.Name == "advance" || spec.Name == "legacy"
			if applet.Asks(act) != want {
				t.Fatalf("unexpected consent for %s", spec.Name)
			}
		}
	}
}
