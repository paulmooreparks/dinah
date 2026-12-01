package mcprelayhost

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/relaytest"
	"studio/internal/relaywire"
)

func TestHostRejectsAnotherUIDWithAValidRouteCapability(t *testing.T) {
	host, address, err := Listen("uid-test")
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	var calls atomic.Int32
	token, err := host.Add(func(ctx context.Context, connection net.Conn) {
		calls.Add(1)
		_, _ = io.Copy(connection, connection)
	})
	if err != nil {
		t.Fatal(err)
	}
	// The fixture exposes only its invented socket so admission must reject
	// the foreign peer even when that peer supplies a valid route capability.
	if err := os.Chmod(filepath.Dir(address), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(address, 0666); err != nil {
		t.Fatal(err)
	}
	relaytest.RunOtherUID(t, "host", address, token)
	if calls.Load() != 0 {
		t.Fatal("the foreign UID reached the route handler")
	}
	owner := connect(t, address, token)
	if err := owner.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Write([]byte("owner")); err != nil {
		t.Fatal(err)
	}
	var got [5]byte
	if _, err := io.ReadFull(owner, got[:]); err != nil || string(got[:]) != "owner" {
		t.Fatalf("owner reply %q: %v", got, err)
	}
	if calls.Load() != 1 {
		t.Fatal("the owner did not reach its handler")
	}
}

func TestOtherUIDHelper(t *testing.T) {
	if os.Getenv("RELAY_TEST_UID_MODE") == "" {
		return
	}
	if os.Geteuid() != relaytest.OtherUID {
		t.Fatalf("helper UID is %d", os.Geteuid())
	}
	connection, err := net.DialTimeout("unix", os.Getenv("RELAY_TEST_UID_ADDRESS"), 5*time.Second)
	if err != nil {
		t.Fatalf("fixture did not permit reaching the socket: %v", err)
	}
	defer connection.Close()
	if err := connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := relaywire.Admit(connection, os.Getenv("RELAY_TEST_UID_TOKEN")); err == nil {
		t.Fatal("host admitted a different UID with a valid route capability")
	}
}
