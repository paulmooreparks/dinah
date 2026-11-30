package workspaces

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
)

// ProjectTemplateSource uses the registered export/read representation without
// invoking access checks, resource providers or a complete workspace exporter.
func ProjectTemplateSource(source Source, itemID string) (TemplateSource, error) {
	refused := errors.New("the source cannot be represented as a portable template candidate")
	if IsLocalSource(source) || !ValidTemplateID(itemID) {
		return TemplateSource{}, refused
	}
	kind, ok := LookupSourceKind(source.Kind)
	if !ok || strings.TrimSpace(source.Name) == "" {
		return TemplateSource{}, refused
	}
	item := ExportSource{Kind: source.Kind, Name: source.Name, Extra: copyExtra(source.Extra)}
	if kind.Export != nil {
		source.Extra = copyExtra(source.Extra)
		item = kind.Export(source)
	}
	item.Key, item.Kind, item.Name = itemID, source.Kind, source.Name
	item.Main, item.Local = false, nil
	if kind.Read != nil {
		var err error
		item, err = kind.Read(item)
		if err != nil {
			return TemplateSource{}, refused
		}
	}
	locator := copyExtra(item.Extra)
	if locator == nil {
		locator = map[string]json.RawMessage{}
	}
	connection := ""
	if value, ok := locator["connection"]; ok {
		if json.Unmarshal(value, &connection) != nil {
			return TemplateSource{}, refused
		}
		delete(locator, "connection")
	}
	result := TemplateSource{ID: itemID, Kind: source.Kind, Name: source.Name, Locator: locator, Connection: connection}
	data, err := json.Marshal(result)
	if err != nil || checkTemplateJSON(data) != nil || len(data) > MaxExportDocument {
		return TemplateSource{}, refused
	}
	var value any
	if json.Unmarshal(data, &value) != nil || !portableCandidateValue(value) {
		return TemplateSource{}, refused
	}
	return result, nil
}

func portableCandidateValue(value any) bool {
	switch x := value.(type) {
	case string:
		if filepath.IsAbs(x) || strings.HasPrefix(x, `\\`) || (len(x) >= 3 && x[1] == ':' && (x[2] == '/' || x[2] == '\\')) {
			return false
		}
	case map[string]any:
		for key, v := range x {
			switch strings.ToLower(key) {
			case "workspaceid", "sourceid", "instructions", "agentinstructions", "systemprompt", "prompt":
				return false
			}
			if !portableCandidateValue(v) {
				return false
			}
		}
	case []any:
		for _, v := range x {
			if !portableCandidateValue(v) {
				return false
			}
		}
	}
	return true
}
