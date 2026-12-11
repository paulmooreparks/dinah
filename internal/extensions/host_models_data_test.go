package extensions

import (
	"context"
	"encoding/json"
	"testing"

	extension "github.com/paulmooreparks/dinah-extension-go"
)

// host.models and host.ask need models.ask and reach the window's hooks; a
// failed ask answers with its cost and error in the result. host.data needs
// data.private and keeps named JSON documents in the extension's own folder,
// refusing other names and anything that is not JSON.
func TestHostModelsAskAndPrivateData(t *testing.T) {
	var asked extension.AskInput
	var spent []string
	m := New(t.TempDir(), Hooks{
		Models: func(context.Context) ([]extension.Model, error) {
			return []extension.Model{{Provider: "invented", Model: "small", Name: "Small", Unit: "tokens", Local: true}}, nil
		},
		Spend: func(_ context.Context, id, provider string) error { spent = append(spent, id+" "+provider); return nil },
		Ask: func(_ context.Context, in extension.AskInput) extension.AskResult {
			asked = in
			return extension.AskResult{Provider: in.Provider, Model: in.Model, Cost: extension.Cost{Unit: "tokens", In: 7, Out: 2}, Error: "the invented model stopped"}
		},
	})
	defer m.Close()
	call := func(permissions []string, tool string, input any) (any, error) {
		raw, _ := json.Marshal(input)
		s := scope{workspace: extension.Workspace{ID: "fixture", Path: t.TempDir()}, extensionID: "test.games", permissions: permissions}
		return m.hostCall(context.Background(), s, tool, raw)
	}
	ask := []string{extension.PermissionModelsAsk}
	data := []string{extension.PermissionDataPrivate}

	if _, err := call(data, "host.models", struct{}{}); err == nil {
		t.Fatal("models were listed without models.ask")
	}
	listed, err := call(ask, "host.models", struct{}{})
	if models, ok := listed.([]extension.Model); err != nil || !ok || len(models) != 1 || !models[0].Local {
		t.Fatalf("models %v %v", listed, err)
	}
	result, err := call(ask, "host.ask", extension.AskInput{Provider: "invented", Model: "small", System: "Invented rules.", Input: "{}", JSON: true, MaxTokens: 400})
	answer, ok := result.(extension.AskResult)
	if err != nil || !ok || answer.Cost.In != 7 || answer.Error == "" || asked.MaxTokens != 400 || !asked.JSON {
		t.Fatalf("a failed ask lost its cost or error: %+v %v (asked %+v)", result, err, asked)
	}
	if len(spent) != 1 || spent[0] != "test.games invented" {
		t.Fatalf("the window was told of the spend as %v", spent)
	}
	if _, err := call(ask, "host.ask", extension.AskInput{System: "x"}); err == nil {
		t.Fatal("an ask naming no model was accepted")
	}

	if _, err := call(ask, "host.data", extension.DataInput{Op: "list"}); err == nil {
		t.Fatal("private data was listed without data.private")
	}
	if _, err := call(data, "host.data", extension.DataInput{Op: "write", Name: "table", Document: json.RawMessage(`{"seats":4}`)}); err != nil {
		t.Fatal(err)
	}
	read, err := call(data, "host.data", extension.DataInput{Op: "read", Name: "table"})
	if doc, ok := read.(extension.DataResult); err != nil || !ok || !doc.Found || string(doc.Document) != `{"seats":4}` {
		t.Fatalf("read %+v %v", read, err)
	}
	listedData, err := call(data, "host.data", extension.DataInput{Op: "list"})
	if names, ok := listedData.(extension.DataResult); err != nil || !ok || len(names.Names) != 1 || names.Names[0] != "table" {
		t.Fatalf("list %+v %v", listedData, err)
	}
	for _, bad := range []extension.DataInput{{Op: "write", Name: "../escape", Document: json.RawMessage(`{}`)}, {Op: "write", Name: "table", Document: json.RawMessage(`not json`)}, {Op: "rename", Name: "table"}} {
		if _, err := call(data, "host.data", bad); err == nil {
			t.Fatalf("a bad private data request was accepted: %+v", bad)
		}
	}
	if _, err := call(data, "host.data", extension.DataInput{Op: "delete", Name: "table"}); err != nil {
		t.Fatal(err)
	}
	gone, err := call(data, "host.data", extension.DataInput{Op: "read", Name: "table"})
	if doc, ok := gone.(extension.DataResult); err != nil || !ok || doc.Found {
		t.Fatalf("a deleted document was read: %+v %v", gone, err)
	}
}

func TestCancelledSpendWaitDoesNotEnterProvider(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	asked := 0
	m := New(t.TempDir(), Hooks{
		Spend: func(context.Context, string, string) error { cancel(); return nil },
		Ask:   func(context.Context, extension.AskInput) extension.AskResult { asked++; return extension.AskResult{} },
	})
	defer m.Close()
	raw, _ := json.Marshal(extension.AskInput{Provider: "invented", Model: "small"})
	_, err := m.hostCall(ctx, scope{extensionID: "test.cards", permissions: []string{extension.PermissionModelsAsk}}, "host.ask", raw)
	if err != context.Canceled || asked != 0 {
		t.Fatalf("cancelled wait entered provider: %d %v", asked, err)
	}
}

func TestSpendErrorDoesNotEnterProvider(t *testing.T) {
	asked := 0
	m := New(t.TempDir(), Hooks{
		Spend: func(context.Context, string, string) error { return context.DeadlineExceeded },
		Ask:   func(context.Context, extension.AskInput) extension.AskResult { asked++; return extension.AskResult{} },
	})
	defer m.Close()
	raw, _ := json.Marshal(extension.AskInput{Provider: "invented", Model: "small"})
	_, err := m.hostCall(t.Context(), scope{extensionID: "test.cards", permissions: []string{extension.PermissionModelsAsk}}, "host.ask", raw)
	if err != context.DeadlineExceeded || asked != 0 {
		t.Fatalf("failed notice entered provider: %d %v", asked, err)
	}
}
