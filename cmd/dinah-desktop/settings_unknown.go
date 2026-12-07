package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"sync"
)

// settings.json is written from the Settings this build knows, so a key it
// does not know, such as one a newer build adds or one written in by hand,
// would be lost at the next save. loadSettings keeps those keys as they were
// read (Settings.unknown), and saveSettings writes them back after the known
// ones. A key this build knows is never taken from them, so a known setting
// that is cleared stays cleared.

var (
	settingKeysOnce sync.Once
	settingKeys     map[string]bool
)

// knownSettingKeys are the JSON names of the Settings fields, including the
// legacy ones it still reads.
func knownSettingKeys() map[string]bool {
	settingKeysOnce.Do(func() {
		settingKeys = map[string]bool{}
		t := reflect.TypeOf(Settings{})
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			settingKeys[name] = true
		}
	})
	return settingKeys
}

// unknownSettingKeys are the keys of a settings object that this build does
// not know, with their values as written.
func unknownSettingKeys(b []byte) map[string]json.RawMessage {
	var all map[string]json.RawMessage
	if json.Unmarshal(b, &all) != nil {
		return nil
	}
	known := knownSettingKeys()
	var out map[string]json.RawMessage
	for key, value := range all {
		// encoding/json matches field names without regard to case, so a key
		// that differs from a known one only in case is the known setting.
		if known[key] || knownFold(known, key) {
			continue
		}
		if out == nil {
			out = map[string]json.RawMessage{}
		}
		out[key] = append(json.RawMessage(nil), value...)
	}
	return out
}

func knownFold(known map[string]bool, key string) bool {
	for name := range known {
		if strings.EqualFold(name, key) {
			return true
		}
	}
	return false
}

// withUnknownSettings adds the kept keys, in name order, at the end of the
// indented settings object b, after the known ones.
func withUnknownSettings(b []byte, unknown map[string]json.RawMessage) ([]byte, error) {
	if len(unknown) == 0 {
		return b, nil
	}
	end := bytes.LastIndexByte(b, '}')
	if end < 0 {
		return b, nil
	}
	body := bytes.TrimRight(b[:end], " \t\r\n")
	keys := make([]string, 0, len(unknown))
	for key := range unknown {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var out bytes.Buffer
	out.Write(body)
	empty := bytes.HasSuffix(body, []byte("{"))
	for _, key := range keys {
		name, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		var value bytes.Buffer
		if err = json.Indent(&value, unknown[key], "  ", "  "); err != nil {
			return nil, err
		}
		if !empty {
			out.WriteByte(',')
		}
		empty = false
		out.WriteString("\n  ")
		out.Write(name)
		out.WriteString(": ")
		out.Write(value.Bytes())
	}
	out.WriteString("\n}")
	return out.Bytes(), nil
}
