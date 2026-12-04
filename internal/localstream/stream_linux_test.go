package localstream

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"studio/internal/relaytest"
)

func TestPrivateSocketDirectoryBlocksAnotherUID(t *testing.T) {
	dir := relaytest.Directory(t, 0700)
	address := filepath.Join(dir, "socket")
	listener, err := Listen(address)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	relaytest.RunOtherUID(t, "permission", address, "")
}

func TestPeerCredentialsRejectAnotherUIDAfterConnect(t *testing.T) {
	dir := relaytest.Directory(t, 0700)
	address := filepath.Join(dir, "socket")
	listener, err := Listen(address)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	// Only this invented fixture permits the second UID to reach the socket,
	// isolating the credential check from directory and socket permissions.
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(address, 0666); err != nil {
		t.Fatal(err)
	}
	relaytest.RunOtherUID(t, "connect", address, "")
	if err := listener.(*net.UnixListener).SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	connection, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	if err := CheckPeer(connection); err == nil || !strings.Contains(err.Error(), "peer belongs to another user") {
		t.Fatalf("credential check returned %v", err)
	}
}

func TestListenRefusesAccessibleSocketDirectory(t *testing.T) {
	dir := relaytest.Directory(t, 0755)
	if listener, err := Listen(filepath.Join(dir, "socket")); err == nil {
		listener.Close()
		t.Fatal("non-private directory was accepted")
	}
}

func TestOtherUIDHelper(t *testing.T) {
	mode := os.Getenv("RELAY_TEST_UID_MODE")
	if mode == "" {
		return
	}
	if os.Geteuid() != relaytest.OtherUID {
		t.Fatalf("helper UID is %d", os.Geteuid())
	}
	connection, err := net.DialTimeout("unix", os.Getenv("RELAY_TEST_UID_ADDRESS"), 5*time.Second)
	if connection != nil {
		connection.Close()
	}
	switch mode {
	case "permission":
		if !errors.Is(err, os.ErrPermission) {
			t.Fatalf("private directory returned %v, want permission denied", err)
		}
	case "connect":
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("unknown fixture mode %q", mode)
	}
}
