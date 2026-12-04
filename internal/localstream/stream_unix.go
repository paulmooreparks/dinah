//go:build linux || darwin

// Package localstream provides owner-restricted local byte streams.
package localstream

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
)

// Listen requires an existing private directory owned by the effective user.
// The caller creates a fresh directory per host and never reuses stale sockets.
func Listen(address string) (net.Listener, error) {
	if !filepath.IsAbs(address) {
		return nil, errors.New("relay socket path must be absolute")
	}
	info, err := os.Lstat(filepath.Dir(address))
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm()&0077 != 0 || stat.Uid != uint32(os.Geteuid()) {
		return nil, errors.New("relay socket directory must be private and owned by this user")
	}
	return net.Listen("unix", address)
}

func Dial(ctx context.Context, address string) (net.Conn, error) {
	if !filepath.IsAbs(address) {
		return nil, errors.New("relay socket path must be absolute")
	}
	var dialer net.Dialer
	c, err := dialer.DialContext(ctx, "unix", address)
	if err != nil {
		return nil, err
	}
	if err := CheckPeer(c); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func CheckPeer(c net.Conn) error {
	u, ok := c.(*net.UnixConn)
	if !ok {
		return errors.New("relay requires a Unix socket")
	}
	raw, err := u.SyscallConn()
	if err != nil {
		return err
	}
	var peerErr error
	if err := raw.Control(func(fd uintptr) { peerErr = checkPeerUID(int(fd)) }); err != nil {
		return err
	}
	return peerErr
}
