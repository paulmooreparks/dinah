package localdial

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"studio/internal/localstream"
)

func pipePair(t *testing.T) (io.ReadWriteCloser, net.Conn) {
	t.Helper()
	address := fmt.Sprintf(`\\.\pipe\dinah-relay-client-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	l, err := localstream.Listen(address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	accepted := make(chan net.Conn, 1)
	go func() { c, _ := l.Accept(); accepted <- c }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	select {
	case server := <-accepted:
		if server == nil {
			t.Fatal("accept failed")
		}
		t.Cleanup(func() { server.Close() })
		return c, server
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return nil, nil
}

func result(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("pipe operation did not finish")
	}
	return nil
}

func TestPendingReadAllowsConcurrentWrite(t *testing.T) {
	c, server := pipePair(t)
	data := bytes.Repeat([]byte("invented relay bytes"), 20000)
	read := make(chan error, 1)
	go func() {
		var reply [3]byte
		_, err := io.ReadFull(c, reply[:])
		if err == nil && string(reply[:]) != "ack" {
			err = fmt.Errorf("unexpected reply %q", reply)
		}
		read <- err
	}()
	served := make(chan error, 1)
	go func() {
		got := make([]byte, len(data))
		_, err := io.ReadFull(server, got)
		if err == nil && !bytes.Equal(got, data) {
			err = errors.New("pipe changed the payload")
		}
		if err == nil {
			_, err = server.Write([]byte("ack"))
		}
		served <- err
	}()
	written := make(chan error, 1)
	go func() { _, err := c.Write(data); written <- err }()
	for _, ch := range []<-chan error{written, served, read} {
		if err := result(t, ch); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCloseJoinsPendingReadAndWrite(t *testing.T) {
	c, _ := pipePair(t)
	read, write := make(chan error, 1), make(chan error, 1)
	go func() { _, err := c.Read(make([]byte, 1)); read <- err }()
	go func() { _, err := c.Write(make([]byte, 8<<20)); write <- err }()
	closed := make(chan error, 1)
	go func() { closed <- c.Close() }()
	if err := result(t, closed); err != nil {
		t.Fatal(err)
	}
	for _, ch := range []<-chan error{read, write} {
		if err := result(t, ch); !errors.Is(err, os.ErrClosed) {
			t.Fatalf("pending I/O returned %v", err)
		}
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPeerCloseReturnsEOF(t *testing.T) {
	c, server := pipePair(t)
	server.Close()
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("read returned %v", err)
	}
}

func TestDialHonorsAlreadyCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Dial(ctx, `\\.\pipe\dinah-relay-canceled-test`); !errors.Is(err, context.Canceled) {
		t.Fatalf("dial returned %v", err)
	}
}
