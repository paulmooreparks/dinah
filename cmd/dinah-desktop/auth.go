package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"studio/internal/acp"
)

// Signing in to Devin goes through the protocol. Devin offers its ways of
// signing in when the app initializes it, and answers a request with the
// documented "Authentication required" error (-32000) when the person is not
// signed in. The page then offers Sign In to Devin, and SignIn asks Devin to
// carry out the method it offered (authenticate), which for Devin opens the
// browser on the organisation's sign-in page. The app never sees a password or
// a token; Devin keeps its own.
//
// The page hears about it through the agent:auth event:
//
//	{state: "required", method}   a request was refused until the person signs in
//	{state: "signing-in", method} SignIn is waiting for the browser
//	{state: "signed-in"}          Devin reports the sign-in done
//	{state: "failed", error}      the sign-in did not complete

// errSignIn is what a refused request returns to the page.
var errSignIn = errors.New("Devin needs you to sign in first. Choose Sign In to Devin, then try again.")

// call makes a request of Devin and, when Devin answers that the person must
// sign in first, tells the page so that it can offer the sign-in.
func (a *App) call(conn agentConnection, method string, params, out any) error {
	return a.callWithin(conn, 0, method, params, out)
}

// callWithin is call with a time limit, for a request that should answer
// quickly, such as a list, so that an agent that hangs is reported rather
// than waited on; 0 is no limit.
func (a *App) callWithin(conn agentConnection, limit time.Duration, method string, params, out any) error {
	if a.foundation != nil {
		switch p := params.(type) {
		case acp.SetConfigOptionParams:
			p.SessionID = a.nativeSessionAddress(p.SessionID)
			params = p
		}
	}

	if method == "session/load" || method == "session/resume" {
		if err := a.resetHookWorkForRequest(conn, params); err != nil {
			return err
		}
	}
	ctx := context.Background()
	if limit > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	var err error
	if request, ok := params.(allocationRequest); ok && method == "session/new" {
		err = callNativeAllocation(ctx, conn, request, out)
	} else {
		err = conn.Call(ctx, method, params, out)
	}
	if err == nil && method == "session/close" {
		err = a.resetHookWorkForRequest(conn, params)
	}
	if acp.IsAuthRequired(err) {
		provider := a.providerOf(conn)
		a.refused.refuse(provider, method)
		m, ok := a.providerModuleTable()[provider]
		if ok && m.AuthRequired != nil {
			return m.AuthRequired(a)
		}
		// A provider that signs in outside Dinah (AgentSignIn). The page
		// says how, and offers no sign-in of its own.
		name := providerName(provider)
		if name == "" {
			name = "The agent"
		}
		a.emit("agent:auth", map[string]any{"state": "required", "provider": provider, "outside": true, "detail": m.SignInHelp})
		return errors.New(name + " needs you to sign in. Open Settings > Agents")
	}
	if err == nil && a.refused.any() {
		if provider := a.providerOf(conn); a.refused.answered(provider, method) {
			a.emit("agent:auth", map[string]any{"state": "signed-in", "provider": provider})
		}
	}
	return err
}

// refusedCalls is the request each provider last refused for want of a
// sign-in. A provider that signs in outside the window never says that the
// person has signed in, so the same request going through afterwards is how
// the window learns it, and the page then takes its notice away.
type refusedCalls struct {
	mu sync.Mutex
	by map[string]string
}

func (r *refusedCalls) refuse(provider, method string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.by == nil {
		r.by = map[string]string{}
	}
	r.by[provider] = method
}

func (r *refusedCalls) any() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.by) > 0
}

// answered reports whether the request is the one the provider refused, and
// forgets the refusal when it is.
func (r *refusedCalls) answered(provider, method string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if refused, ok := r.by[provider]; !ok || refused != method {
		return false
	}
	delete(r.by, provider)
	return true
}

// SignIn asks Devin to sign the person in, starting Devin first if it is not
// running. It returns when Devin reports the sign-in done or failed, which
// takes as long as the person needs in the browser.
func (a *App) SignIn() error {
	return a.AgentSignIn(a.defaultProvider())
}
