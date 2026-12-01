package relaywire

import (
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
)

const testToken = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"

func TestAdmissionLeavesFollowingMCPBytesUntouched(t *testing.T) {
	const mcp = "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\"}\n"
	r := strings.NewReader(prefix + testToken + "\n" + mcp)
	if token, err := Token(r); err != nil || token != testToken {
		t.Fatalf("token %q: %v", token, err)
	}
	remaining, err := io.ReadAll(r)
	if err != nil || string(remaining) != mcp {
		t.Fatalf("MCP bytes changed: %q, %v", remaining, err)
	}
}

func TestAdmissionRefusesInvalidOffers(t *testing.T) {
	for _, offer := range []string{
		"dinah-relay/2 " + testToken + "\n",
		prefix + "short\n",
		prefix + strings.Repeat("A", 129) + "\n",
		prefix + strings.ToLower(testToken) + "\n",
		prefix + testToken + "\r\n",
		strings.Repeat("A", MaxAdmission),
	} {
		if _, err := Token(strings.NewReader(offer)); err == nil {
			t.Fatal("invalid offer was accepted")
		}
	}
}

func TestAdmissionHandlesFragmentedReply(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	done := make(chan error, 1)
	go func() {
		_, err := Token(server)
		if err == nil {
			for _, b := range []byte("OK\n") {
				_, err = server.Write([]byte{b})
				if err != nil {
					break
				}
			}
		}
		done <- err
	}()
	if err := Admit(client, testToken); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestAdmissionRejectsTruncatedLine(t *testing.T) {
	if _, err := Token(bytes.NewBufferString(prefix + testToken)); err != io.EOF {
		t.Fatalf("truncated admission: %v", err)
	}
}
