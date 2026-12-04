package main

import (
	"encoding/json"
	"testing"

	"studio/internal/acp"
	"studio/internal/providers"
)

func TestApproveEverythingChoosesByKindAndPrefersAllowAlways(t *testing.T) {
	cases := []struct {
		name    string
		options []acp.PermissionOption
		want    string
		ok      bool
	}{
		{"allow_always before allow_once", []acp.PermissionOption{{OptionID: "once", Kind: "allow_once", Name: "Allow once"}, {OptionID: "always", Kind: "allow_always", Name: "Allow always"}, {OptionID: "no", Kind: "reject_once", Name: "Reject"}}, "always", true},
		{"allow_once when no allow_always", []acp.PermissionOption{{OptionID: "no", Kind: "reject_once"}, {OptionID: "once", Kind: "allow_once"}}, "once", true},
		// A label that says allow is not a kind. Only the protocol's kind decides.
		{"label is ignored", []acp.PermissionOption{{OptionID: "a", Kind: "reject_always", Name: "Allow always"}, {OptionID: "b", Kind: "reject_once", Name: "Allow"}}, "", false},
		{"neither kind is offered", []acp.PermissionOption{{OptionID: "no", Kind: "reject_once"}}, "", false},
		{"no options", nil, "", false},
		{"an option without an id is not chosen", []acp.PermissionOption{{Kind: "allow_always"}, {OptionID: "once", Kind: "allow_once"}}, "once", true},
	}
	for _, tc := range cases {
		got, ok := approveEverythingChoice(tc.options)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: got %q %v, want %q %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func modeOption(values ...string) acp.ConfigOption {
	var offered []map[string]string
	for _, v := range values {
		offered = append(offered, map[string]string{"value": v, "name": v})
	}
	data, _ := json.Marshal(offered)
	return acp.ConfigOption{ID: "mode", Category: "mode", Type: "select", CurrentValue: json.RawMessage(`"default"`), Options: data}
}

func TestAutoModeIsReadFromTheReportedValues(t *testing.T) {
	choice := func(opts []acp.ConfigOption, chosen map[string]json.RawMessage) string {
		return string(autoModeChoices(opts, chosen)["mode"])
	}
	if got := choice([]acp.ConfigOption{modeOption("default", "accept-edits", "auto", "plan")}, nil); got != `"auto"` {
		t.Fatalf("an offered auto mode was not chosen: %q", got)
	}
	if got := choice([]acp.ConfigOption{modeOption("default", "Auto")}, nil); got != `"Auto"` {
		t.Fatalf("the value must be the one the session reported, with its own spelling: %q", got)
	}
	if got := choice([]acp.ConfigOption{modeOption("default", "accept-edits", "plan")}, nil); got != "" {
		t.Fatalf("a session that offers no auto mode was changed: %q", got)
	}
	// The label is not the value: an option named Auto with another id is not chosen.
	odd := modeOption("default")
	odd.Options = json.RawMessage(`[{"value":"yolo","name":"Auto"}]`)
	if got := choice([]acp.ConfigOption{odd}, nil); got != "" {
		t.Fatalf("a mode was chosen by its label: %q", got)
	}
	// A mode the chat already has chosen is kept.
	kept := map[string]json.RawMessage{"mode": json.RawMessage(`"plan"`)}
	if got := choice([]acp.ConfigOption{modeOption("default", "auto", "plan")}, kept); got != `"plan"` {
		t.Fatalf("a chosen mode was replaced: %q", got)
	}
	// The map handed in is never changed, and other settings stay.
	other := map[string]json.RawMessage{"model": json.RawMessage(`"fast"`)}
	out := autoModeChoices([]acp.ConfigOption{modeOption("default", "auto")}, other)
	if _, changed := other["mode"]; changed || string(out["model"]) != `"fast"` || string(out["mode"]) != `"auto"` {
		t.Fatalf("settings: in %v out %v", other, out)
	}
}

func TestApproveEverythingAppliesToAntigravityChatsOnly(t *testing.T) {
	a := NewApp()
	for _, tc := range []struct {
		approvals string
		chat      string
		want      bool
	}{
		{ApprovalsAll, "antigravity:abc", true},
		{ApprovalsAll, "codex:abc", false},
		{ApprovalsAll, "claude:abc", false},
		{ApprovalsAsk, "antigravity:abc", false},
		{ApprovalsDevin, "antigravity:abc", false},
		{ApprovalsDinah, "antigravity:abc", false},
	} {
		a.mu.Lock()
		a.settings.Approvals = tc.approvals
		a.mu.Unlock()
		if got := a.approvesEverythingFor(tc.chat); got != tc.want {
			t.Errorf("approvals %q, chat %q: got %v, want %v", tc.approvals, tc.chat, got, tc.want)
		}
	}
}

func TestAntigravitySessionsAreGivenTheAppletServer(t *testing.T) {
	if !providers.For(antigravityID).ManagedServers {
		t.Fatal("an Antigravity session is not started with the applet server")
	}
}
