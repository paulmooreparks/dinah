//go:build !windows

// Package localdial connects to the window's relay endpoint from the thin relay
// program. On systems with Unix sockets it is the local stream transport's own
// dial, which checks that the window belongs to the same user.
package localdial

import (
	"context"
	"io"

	"studio/internal/localstream"
)

// Dial connects to a Unix socket in an owner-only directory and checks the
// peer's user.
func Dial(ctx context.Context, address string) (io.ReadWriteCloser, error) {
	return localstream.Dial(ctx, address)
}
