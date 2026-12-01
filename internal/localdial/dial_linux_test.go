package localdial

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"studio/internal/localstream"
	"studio/internal/relaytest"
)

func TestOwnerDialExchangesBytesWithOwnerSocket(t *testing.T) {
	dir := relaytest.Directory(t, 0700)
	address := filepath.Join(dir, "socket")
	listener, err := localstream.Listen(address)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		connection, err := listener.Accept()
		if err == nil {
			defer connection.Close()
			_, err = io.Copy(connection, connection)
		}
		done <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	connection, err := Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	c, ok := connection.(net.Conn)
	if !ok {
		t.Fatal("Unix dial did not return a connection with deadlines")
	}
	if err := c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Write([]byte("invented")); err != nil {
		t.Fatal(err)
	}
	var got [8]byte
	if _, err := io.ReadFull(connection, got[:]); err != nil || string(got[:]) != "invented" {
		t.Fatalf("reply %q: %v", got, err)
	}
	connection.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestDialRejectsServerOwnedByAnotherUID(t *testing.T) {
	dir := relaytest.Directory(t, 0700)
	address := filepath.Join(dir, "socket")
	listener, err := localstream.Listen(address)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(address, 0666); err != nil {
		t.Fatal(err)
	}
	relaytest.RunOtherUID(t, "dial", address, "")
}

func TestOtherUIDHelper(t *testing.T) {
	if os.Getenv("RELAY_TEST_UID_MODE") == "" {
		return
	}
	if os.Geteuid() != relaytest.OtherUID {
		t.Fatalf("helper UID is %d", os.Geteuid())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	connection, err := Dial(ctx, os.Getenv("RELAY_TEST_UID_ADDRESS"))
	if connection != nil {
		connection.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "peer belongs to another user") {
		t.Fatalf("dial returned %v", err)
	}
}
