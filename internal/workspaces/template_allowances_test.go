package workspaces

import (
	"encoding/json"
	"testing"
)

func TestTemplateAllowanceContract(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		valid     bool
	}{
		{"valid", `{"lead":"lead","allowances":[{"provider":"invented","allowance":10}]}`, true},
		{"zero", `{"lead":"lead","allowances":[{"provider":"invented","allowance":0}]}`, true},
		{"unknown lead", `{"lead":"other","allowances":[{"provider":"invented","allowance":10}]}`, false},
		{"duplicate provider", `{"lead":"lead","allowances":[{"provider":"invented","allowance":1},{"provider":"invented","allowance":2}]}`, false},
		{"negative", `{"lead":"lead","allowances":[{"provider":"invented","allowance":-1}]}`, false},
		{"fraction", `{"lead":"lead","allowances":[{"provider":"invented","allowance":1.5}]}`, false},
		{"missing count", `{"lead":"lead","allowances":[{"provider":"invented"}]}`, false},
		{"stored units", `{"lead":"lead","allowances":[{"provider":"invented","allowance":1,"unit":"tokens"}]}`, false},
		{"local chat identity", `{"lead":"lead","chatId":"private-chat","allowances":[]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := templateDocument(t, func(v map[string]any) {
				v["team"] = map[string]any{"lead": map[string]any{"id": "lead", "title": "Invented lead", "remit": "Invented remit", "provider": "invented"}, "budgets": []json.RawMessage{json.RawMessage(tc.raw)}}
			})
			_, err := ReadTemplate(doc)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}
