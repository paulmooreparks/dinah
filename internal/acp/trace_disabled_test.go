package acp

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"studio/internal/appletcontext"
	"testing"
)

func TestDisabledTraceAllocatesNothing(t *testing.T) {
	id := json.RawMessage(`"invented-request"`)
	m := message{ID: &id, Method: "session/update"}
	line := []byte(strings.Repeat("invented payload ", 4096))
	for _, headers := range []bool{false, true} {
		name := "full"
		if headers {
			name = "headers"
		}
		t.Run(name, func(t *testing.T) {
			c := &Conn{headersOnly: headers}
			c.RegisterTraceRedactor(func(string) string { panic("disabled trace invoked redaction") })
			allocations := testing.AllocsPerRun(1000, func() {
				c.traceMessage("recv", m, line)
				c.traceMessage("send", m, line)
				c.traceLine("recv ", line)
			})
			if allocations != 0 {
				t.Fatalf("disabled trace allocated %g times per receive/send pair", allocations)
			}
		})
	}
}

func BenchmarkProtocolTraceLine(b *testing.B) {
	line := []byte(`{"method":"session/update","params":{"text":"` + strings.Repeat("x", 4096) + `"}}`)
	id := json.RawMessage(`"invented-request"`)
	m := message{ID: &id, Method: "session/update"}
	for _, enabled := range []bool{false, true} {
		for _, headers := range []bool{false, true} {
			name := "off/full"
			if enabled {
				name = "on/full"
			}
			if headers {
				name = strings.TrimSuffix(name, "full") + "headers"
			}
			b.Run(name, func(b *testing.B) {
				c := &Conn{headersOnly: headers}
				if enabled {
					c.trace = io.Discard
				}
				c.RegisterTraceRedactor(appletcontext.Redact)
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					c.traceMessage("recv", m, line)
				}
			})
		}
	}
}

func TestEnabledTraceKeepsFullLineOutput(t *testing.T) {
	var output bytes.Buffer
	c := &Conn{trace: &output}
	c.RegisterTraceSecret("invented-secret")
	line := []byte(`{"method":"session/update","params":{"text":"invented-secret"}}`)
	c.traceMessage("recv", message{Method: "session/update"}, line)
	c.traceMessage("send", message{Method: "session/update"}, line)
	want := "recv {\"method\":\"session/update\",\"params\":{\"text\":\"[redacted]\"}}\nsend {\"method\":\"session/update\",\"params\":{\"text\":\"[redacted]\"}}\n"
	if output.String() != want {
		t.Fatalf("enabled trace output changed: %q", output.String())
	}
}
