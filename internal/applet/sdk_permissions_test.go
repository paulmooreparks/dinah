package applet

import (
	"testing"

	extension "github.com/paulmooreparks/dinah-extension-go"
)

func TestSDKModelAndPrivateDataCapabilities(t *testing.T) {
	model, data := extension.PermissionModelsAsk, extension.PermissionDataPrivate
	if !SupportedCapability(model) || !SupportedCapability(data) {
		t.Fatalf("SDK permissions are unavailable: models=%v private=%v", SupportedCapability(model), SupportedCapability(data))
	}
	for _, row := range []struct {
		cap, effect string
		asks        bool
	}{
		{model, "", true}, {model, "read", false}, {model, "local", false}, {model, "history", true}, {model, "network", true},
		{data, "", false}, {data, "read", false}, {data, "local", false}, {data, "history", true}, {data, "network", true},
	} {
		if got := Asks(Action{Effect: row.effect, Capabilities: []string{row.cap}}); got != row.asks {
			t.Errorf("%s effect %q asks=%v want=%v", row.cap, row.effect, got, row.asks)
		}
	}
	if !Effectful(model) || Effectful(data) {
		t.Fatal("SDK omitted-effect defaults differ")
	}
	if SupportedCapability("invented.unknown") {
		t.Fatal("unknown capability became supported")
	}
}
