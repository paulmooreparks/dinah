package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"studio/internal/acp"
)

// An agent that answers session/delete for a session it no longer has with an
// error of its own, not ACP's resource-not-found code, still has the session
// gone when it is absent from the agent's session/list. ACP documents
// session/delete as removing the session from those results, so an agent that
// advertises listing is asked, and Delete Now finishes. An agent that does not
// advertise listing, or still lists the session, keeps the error.
func TestCleanupDeleteProviderAcceptsASessionTheAgentNoLongerLists(t *testing.T) {
	refusal := &acp.Error{Code: -32016, Message: "Session not found"}
	cases := []struct {
		name    string
		list    bool
		listed  []string
		wantErr bool
	}{
		{"absent from the list", true, []string{"another-session"}, false},
		{"still listed", true, []string{"gone-session"}, true},
		{"listing not advertised", false, nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, conn := providerTestApp(t)
			wrapped := &goneSessionConn{testProviderConnection: conn, deleteErr: refusal, listed: c.listed}
			init := a.runtime.ProviderLocked("codex").Initialization()
			init.AgentCapabilities.SessionCapabilities.Delete = &struct{}{}
			if c.list {
				init.AgentCapabilities.SessionCapabilities.List = &struct{}{}
			}
			a.runtime.PutProviderLocked("codex", newTestProvider(wrapped, init))
			supported, err := a.cleanupDeleteProvider(LogicalChatMember{Provider: "codex", NativeID: "gone-session"})
			if !supported || (err != nil) != c.wantErr {
				t.Fatalf("cleanupDeleteProvider = supported:%v err:%v; want an error: %v", supported, err, c.wantErr)
			}
			if c.wantErr && !errors.Is(err, refusal) {
				t.Fatalf("the agent's own error was not kept: %v", err)
			}
			if !c.list && wrapped.listCalls != 0 {
				t.Fatal("session/list was called on an agent that does not advertise it")
			}
		})
	}
}

type goneSessionConn struct {
	*testProviderConnection
	deleteErr error
	listed    []string
	listCalls int
}

func (g *goneSessionConn) Call(ctx context.Context, method string, params, out any) error {
	switch method {
	case "session/delete":
		return g.deleteErr
	case "session/list":
		g.listCalls++
		result := acp.ListSessionsResult{Sessions: []acp.SessionInfo{}}
		for _, id := range g.listed {
			result.Sessions = append(result.Sessions, acp.SessionInfo{SessionID: id, Cwd: "C:/Fixture"})
		}
		b, _ := json.Marshal(result)
		return json.Unmarshal(b, out)
	}
	return g.testProviderConnection.Call(ctx, method, params, out)
}
