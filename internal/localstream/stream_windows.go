package localstream

import (
	"context"
	"fmt"
	"net"
	"strings"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// Listen admits only local processes running as the current user. go-winio
// creates pipes with FILE_PIPE_REJECT_REMOTE_CLIENTS even in byte mode.
func Listen(address string) (net.Listener, error) {
	if !strings.HasPrefix(address, `\\.\pipe\`) {
		return nil, fmt.Errorf("relay requires a local named pipe")
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(address, &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;" + user.User.Sid.String() + ")",
		InputBufferSize:    65536, OutputBufferSize: 65536,
	})
}

func Dial(ctx context.Context, address string) (net.Conn, error) {
	if !strings.HasPrefix(address, `\\.\pipe\`) {
		return nil, fmt.Errorf("relay requires a local named pipe")
	}
	return winio.DialPipeContext(ctx, address)
}

// CheckPeer is enforced by the pipe's explicit SID ACL and remote rejection.
func CheckPeer(net.Conn) error { return nil }
