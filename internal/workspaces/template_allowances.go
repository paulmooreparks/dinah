package workspaces

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

type TemplateAllowance struct {
	Provider  string `json:"provider"`
	Allowance int    `json:"allowance"`
}

type TemplateAllowanceSet struct {
	Lead       string              `json:"lead"`
	Allowances []TemplateAllowance `json:"allowances"`
}

// ReadTemplateAllowanceSet validates the frozen portable allowance object.
// Runtime chat identities and stored provider units have no field here.
func ReadTemplateAllowanceSet(data []byte) (TemplateAllowanceSet, error) {
	var wire struct {
		Lead       string `json:"lead"`
		Allowances []struct {
			Provider  string `json:"provider"`
			Allowance *int   `json:"allowance"`
		} `json:"allowances"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&wire); err != nil {
		return TemplateAllowanceSet{}, errors.New("invalid template allowance set")
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF || !ValidTemplateID(wire.Lead) || wire.Allowances == nil {
		return TemplateAllowanceSet{}, errors.New("invalid template allowance set")
	}
	result := TemplateAllowanceSet{Lead: wire.Lead, Allowances: []TemplateAllowance{}}
	seen := map[string]bool{}
	for _, item := range wire.Allowances {
		if strings.TrimSpace(item.Provider) == "" || seen[item.Provider] || item.Allowance == nil || *item.Allowance < 0 {
			return TemplateAllowanceSet{}, errors.New("invalid template allowance provider or count")
		}
		seen[item.Provider] = true
		result.Allowances = append(result.Allowances, TemplateAllowance{Provider: item.Provider, Allowance: *item.Allowance})
	}
	return result, nil
}
