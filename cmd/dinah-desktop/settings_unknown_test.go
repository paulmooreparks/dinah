package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A key in settings.json that this build does not know survives a save, so a
// setting a newer build adds, or one written in by hand, is not lost when an
// older window saves its settings. On 7 December 2026 the key that turns on
// Claude's protocol trace was set in the file and gone by the afternoon.
func TestSavingSettingsKeepsKeysThisBuildDoesNotKnow(t *testing.T) {
	providerTestApp(t)
	path := filepath.Join(configDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"approvals":"devin","newWindowMode":"floating","workspace":"","aNewerBuildsSetting":{"on":true,"level":3}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.Recent = []string{"C:/Invented"}
	copied, err := s.clone()
	if err != nil {
		t.Fatal(err)
	}
	if err = saveSettings(copied); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]json.RawMessage
	if err = json.Unmarshal(b, &saved); err != nil {
		t.Fatalf("the saved settings are not JSON: %v\n%s", err, b)
	}
	var kept struct {
		On    bool `json:"on"`
		Level int  `json:"level"`
	}
	if raw, ok := saved["aNewerBuildsSetting"]; !ok || json.Unmarshal(raw, &kept) != nil || !kept.On || kept.Level != 3 {
		t.Fatalf("the unknown key was not kept as it was:\n%s", b)
	}
	var recent []string
	if json.Unmarshal(saved["recent"], &recent) != nil || len(recent) != 1 || recent[0] != "C:/Invented" {
		t.Fatalf("the change made before the save was lost:\n%s", b)
	}
}
