package relaywire

import (
	"bytes"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
)

const v1 = prefix + "1 "

const testToken = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"

func TestAdmissionLeavesFollowingMCPBytesUntouched(t *testing.T) {
	const mcp = "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\"}\n"
	r := strings.NewReader(v1 + testToken + "\n" + mcp)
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
		v1 + "short\n",
		v1 + strings.Repeat("A", 129) + "\n",
		v1 + strings.ToLower(testToken) + "\n",
		v1 + testToken + "\r\n",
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
	if _, err := Token(bytes.NewBufferString(v1 + testToken)); err != io.EOF {
		t.Fatalf("truncated admission: %v", err)
	}
}

func TestOfferReportsTheVersionAndTokenOfferedWithoutJudgingIt(t *testing.T) {
	version, token, err := Offer(strings.NewReader("dinah-relay/7 " + testToken + "\n"))
	if err != nil || version != 7 || token != testToken {
		t.Fatalf("offer %d %q: %v", version, token, err)
	}
	for _, bad := range []string{"dinah-relay/ " + testToken + "\n", "dinah-relay/0 " + testToken + "\n", "dinah-relay/x " + testToken + "\n", "dinah-relay/1" + testToken + "\n"} {
		if _, _, err := Offer(strings.NewReader(bad)); err == nil {
			t.Fatalf("malformed offer %q was accepted", bad)
		}
	}
}

func TestTokenNamesBothVersionsOfAMismatch(t *testing.T) {
	_, err := Token(strings.NewReader("dinah-relay/9 " + testToken + "\n"))
	var mismatch *VersionError
	if !errors.As(err, &mismatch) || mismatch.Host != Version || mismatch.Relay != 9 {
		t.Fatalf("got %v", err)
	}
	for _, want := range []string{"protocol 9", "protocol " + strconv.Itoa(Version), "reinstall"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the error %q lacks %q", err, want)
		}
	}
}

// A host that refuses another version says so, and the relay's admission turns
// that into an error naming both versions rather than a bare refusal.
func TestAdmitReportsAVersionRefusalByName(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	go func() {
		defer server.Close()
		line, err := ReadLine(server)
		if err != nil || line != v1[:len(v1)-1]+" "+testToken {
			return
		}
		_, _ = io.WriteString(server, "NO version host=2 relay=1\n")
	}()
	err := Admit(client, testToken)
	var mismatch *VersionError
	if !errors.As(err, &mismatch) || mismatch.Host != 2 || mismatch.Relay != 1 {
		t.Fatalf("got %v", err)
	}
}

func TestAnUnknownCapabilityIsAPlainRefusalNotAVersionError(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	go func() {
		defer server.Close()
		_, _ = ReadLine(server)
		_, _ = io.WriteString(server, "NO\n")
	}()
	err := Admit(client, testToken)
	var mismatch *VersionError
	if err == nil || errors.As(err, &mismatch) {
		t.Fatalf("got %v", err)
	}
}
