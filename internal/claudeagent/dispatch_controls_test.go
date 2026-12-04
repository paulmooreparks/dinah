package claudeagent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/acpprefix"
)

func dispatchFixture(mode string) {
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var m struct {
			ID     json.RawMessage  `json:"id"`
			Method string           `json:"method"`
			Params acp.PromptParams `json:"params"`
		}
		if in.Decode(&m) != nil {
			return
		}
		if m.ID == nil {
			continue
		}
		result := any(map[string]any{})
		switch m.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": 1}
		case "session/new":
			result = map[string]any{"sessionId": "abc"}
		case "session/prompt":
			if mode == "cancel" {
				continue
			}
			if mode == "error" {
				out.Encode(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32002, "message": "invented rejected request", "data": map[string]any{"detail": "invented detail"}}})
				continue
			}
			result = json.RawMessage(`{"stopReason":"end_turn","sessionId":"abc","nested":{"subagentSessionId":"child","count":12345678901234567}}`)
		}
		out.Encode(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": result})
	}
}

func TestPromptDispatchResponseErrorCancellationParity(t *testing.T) {
	for _, kind := range []string{"claude", "shared"} {
		for _, mode := range []string{"success", "error", "cancel", "pre-cancel", "closed"} {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				t.Setenv("CLAUDE_DISPATCH_FIXTURE", mode)
				trace := &dispatchTrace{}
				base, err := acp.Start(os.Args[0], nil, t.TempDir(), &recorder{}, acp.Options{Trace: trace})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(base.Close)
				prefix := "claude:"
				var c dispatchPeer = &Conn{Conn: base}
				if kind == "shared" {
					prefix = "antigravity:"
					c = &acpprefix.Conn{Conn: base, Prefix: prefix}
				}
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				if err = c.Call(ctx, "initialize", acp.InitializeParams{ProtocolVersion: 1}, nil); err != nil {
					t.Fatal(err)
				}
				params := acp.PromptParams{SessionID: prefix + "abc", Prompt: []acp.ContentBlock{{Type: "text", Text: "invented prompt"}}}
				var ordinary json.RawMessage
				var ordinaryError []byte
				if mode == "success" || mode == "error" {
					ordinaryErr := c.Call(ctx, "session/prompt", params, &ordinary)
					if mode == "error" {
						var protocolErr *acp.Error
						if !errors.As(ordinaryErr, &protocolErr) || protocolErr.Code != -32002 {
							t.Fatal("ordinary error control failed", ordinaryErr)
						}
						ordinaryError, _ = json.Marshal(protocolErr)
					} else if ordinaryErr != nil {
						t.Fatal(ordinaryErr)
					}
				}
				if mode == "pre-cancel" {
					cancel()
				}
				if mode == "closed" {
					base.Close()
				}
				var count atomic.Int32
				var answer json.RawMessage
				err = c.PromptWithDispatch(ctx, params, &answer, func() {
					count.Add(1)
					if mode == "cancel" {
						cancel()
					}
				})
				switch mode {
				case "success":
					if err != nil || string(answer) != string(ordinary) {
						t.Fatal("response mapping differs", string(answer), string(ordinary), err)
					}
					if !strings.Contains(string(answer), prefix+"child") || !strings.Contains(string(answer), "12345678901234567") {
						t.Fatal("nested ID or exact numeric token lost")
					}
				case "error":
					var protocolErr *acp.Error
					if !errors.As(err, &protocolErr) || protocolErr.Code != -32002 || protocolErr.Message != "invented rejected request" {
						t.Fatal("error mapping differs", err)
					}
					mapped, _ := json.Marshal(protocolErr)
					if string(mapped) != string(ordinaryError) {
						t.Fatal("supported error fields differ from ordinary call")
					}
					if !strings.Contains(trace.snapshot(), `"detail":"invented detail"`) {
						t.Fatal("wire trace lost full error data")
					}
				case "cancel", "pre-cancel":
					if !errors.Is(err, context.Canceled) {
						t.Fatal("cancellation changed", err)
					}
				case "closed":
					if err == nil {
						t.Fatal("closed transport accepted request")
					}
				}
				want := int32(1)
				if mode == "closed" || mode == "pre-cancel" {
					want = 0
				}
				if count.Load() != want {
					t.Fatal("dispatch callback count", count.Load(), want)
				}
				if want == 1 && !strings.Contains(trace.snapshot(), `"sessionId":"abc"`) {
					t.Fatal("callback without native request write")
				}
			})
		}
	}
}
