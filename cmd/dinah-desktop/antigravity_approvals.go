package main

import (
	"encoding/json"
	"strings"

	"studio/internal/acp"
	"studio/internal/agents"
)

// Antigravity asks the person before it acts, and the person chose Approve
// Everything because they do not want to be asked. Its Auto mode is not offered
// on every account, so Dinah also answers the agent's own permission requests
// when that setting is chosen, and selects Auto when the session offers it.

// approveEverythingChoice picks the option to answer a session/request_permission
// with: the one whose ACP kind is allow_always, or else the one whose kind is
// allow_once. It reads the kind the protocol documents and never the label, which
// is for the person to read. It reports false when neither kind is offered, and the
// person is asked as before.
// https://agentclientprotocol.com/protocol/tool-calls#permission-options
func approveEverythingChoice(options []acp.PermissionOption) (string, bool) {
	for _, kind := range []string{"allow_always", "allow_once"} {
		for _, o := range options {
			if o.Kind == kind && o.OptionID != "" {
				return o.OptionID, true
			}
		}
	}
	return "", false
}

// approvesEverythingFor says whether Dinah answers an Antigravity chat's
// permission requests itself: the chat belongs to Antigravity and the
// person's approvals setting is Approve Everything.
func (a *App) approvesEverythingFor(chat string) bool {
	if a.chatProviderOf(chat) != antigravityID {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings.Approvals == ApprovalsAll
}

// autoModeChoices adds the session's Auto mode to the settings a chat is
// restored with, when Antigravity offers it. The value is read from the Mode
// option's own list of values, by the id the protocol gives the mode, and never
// from a label. A mode the person already chose for the chat is left as it is, and
// a session that offers no Auto mode, as on some accounts, changes nothing.
func autoModeChoices(opts []acp.ConfigOption, chosen map[string]json.RawMessage) map[string]json.RawMessage {
	for _, o := range opts {
		if o.Type != "select" || (o.ID != "mode" && o.Category != "mode") {
			continue
		}
		if _, has := chosen[o.ID]; has {
			return chosen
		}
		for _, value := range agents.OptionValues(o) {
			if strings.EqualFold(value, "auto") {
				raw, err := json.Marshal(value)
				if err != nil {
					return chosen
				}
				out := make(map[string]json.RawMessage, len(chosen)+1)
				for id, v := range chosen {
					out[id] = v
				}
				out[o.ID] = raw
				return out
			}
		}
		return chosen
	}
	return chosen
}
