package acp

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func TestIsAuthRequired(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{&Error{Code: CodeAuthRequired, Message: "Authentication required"}, true},
		{fmt.Errorf("session/new: %w", &Error{Code: -32000}), true},
		{&Error{Code: -32002, Message: "Resource not found"}, false},
		{errors.New("the agent stopped"), false},
		{nil, false},
	}
	for _, c := range cases {
		if got := IsAuthRequired(c.err); got != c.want {
			t.Errorf("IsAuthRequired(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

func TestErrorRetainsDataAndIsResourceNotFound(t *testing.T) {
	raw := `{"jsonrpc":"2.0","id":7,"error":{"code":-32016,"message":"Session not found","data":{"cognition.ai/errorKind":"session_not_found","cognition.ai/retryable":false}}}`
	var msg message
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if msg.Error == nil || len(msg.Error.Data) == 0 {
		t.Fatalf("Error.Data was not retained: %+v", msg.Error)
	}
	if !IsResourceNotFound(msg.Error) {
		t.Fatalf("IsResourceNotFound(devin session_not_found) = false, want true")
	}

	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"acp-code", &Error{Code: CodeResourceNotFound, Message: "Resource not found"}, true},
		{"wrapped-acp-code", fmt.Errorf("session/load: %w", &Error{Code: CodeResourceNotFound}), true},
		{"devin-session-not-found", &Error{Code: -32016, Message: "Session not found", Data: json.RawMessage(`{"cognition.ai/errorKind":"session_not_found","cognition.ai/retryable":false}`)}, true},
		{"wrapped-devin-session-not-found", fmt.Errorf("session/load: %w", &Error{Code: -32016, Data: json.RawMessage(`{"cognition.ai/errorKind":"session_not_found"}`)}), true},
		{"other-32016-kind", &Error{Code: -32016, Message: "Rate limited", Data: json.RawMessage(`{"cognition.ai/errorKind":"rate_limited"}`)}, false},
		{"other-32016-empty-data", &Error{Code: -32016, Message: "Session not found"}, false},
		{"other-32016-bad-json", &Error{Code: -32016, Message: "Bad", Data: json.RawMessage(`not-json`)}, false},
		{"auth-required", &Error{Code: CodeAuthRequired, Message: "Authentication required"}, false},
		{"plain-error", errors.New("not found"), false},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		if got := IsResourceNotFound(tc.err); got != tc.want {
			t.Errorf("%s: IsResourceNotFound = %v, want %v", tc.name, got, tc.want)
		}
	}
}
