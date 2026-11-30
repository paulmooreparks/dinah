package workspaces

import (
	"context"
	"reflect"
	"testing"
)

func TestTemplateValidationIncludesPortableAndSyntheticItemIDs(t *testing.T) {
	doc := templateDocument(t, func(v map[string]any) {
		v["sources"] = []any{map[string]any{"id": "source", "kind": "unavailable-kind", "name": "Invented source", "locator": map[string]any{}}}
		v["folder"] = map[string]any{"directories": []string{"notes"}}
		v["team"] = map[string]any{
			"lead":    map[string]any{"id": "lead", "title": "Lead", "remit": "Invented remit", "provider": "unavailable-program"},
			"members": []any{map[string]any{"id": "member", "lead": "lead", "title": "Member", "remit": "Invented remit", "provider": "unavailable-program"}},
			"groups":  []any{map[string]any{"id": "group", "title": "Invented group", "members": []string{"lead", "member"}}},
			"budgets": []any{map[string]any{"lead": "lead", "allowances": []any{map[string]any{"provider": "invented", "allowance": 10}}}},
		}
	})
	result, err := ValidateTemplate(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"source", "directory:notes", "lead", "member", "group", "@budget:0"}
	if !reflect.DeepEqual(result.ItemIDs, want) {
		t.Fatalf("item IDs: %v", result.ItemIDs)
	}
	if len(result.Findings) != 0 {
		t.Fatal("pure structural validation claimed target or program availability")
	}
}

func TestTemplateValidationEmptyArraysRemainPresent(t *testing.T) {
	result, err := ValidateTemplate(context.Background(), templateDocument(t, nil))
	if err != nil || result.ItemIDs == nil || result.Findings == nil {
		t.Fatalf("empty arrays: %+v, %v", result, err)
	}
}
