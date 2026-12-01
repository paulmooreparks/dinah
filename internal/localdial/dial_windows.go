// Package localdial connects to the window's relay endpoint from the thin relay
// program. It exists so that the program imports no more than it needs: the
// pipe library the window listens with links a cryptographic package whose
// private memory alone is larger than the whole relay should be.
package localdial

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var waitNamedPipe = windows.NewLazySystemDLL("kernel32.dll").NewProc("WaitNamedPipeW")

// Dial opens the named pipe the window listens on, as a client that the server
// may identify but not impersonate. A pipe whose instances are all busy is waited
// for until ctx ends, as the documented client procedure for named pipes says
// (CreateFile, then WaitNamedPipe on ERROR_PIPE_BUSY).
// https://learn.microsoft.com/en-us/windows/win32/ipc/named-pipe-client
// The stream has no deadlines: the caller bounds what it waits for.
func Dial(ctx context.Context, address string) (io.ReadWriteCloser, error) {
	if !strings.HasPrefix(address, `\\.\pipe\`) {
		return nil, errors.New("relay requires a local named pipe")
	}
	name, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return nil, err
	}
	for {
		handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
			windows.FILE_ATTRIBUTE_NORMAL|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS, 0)
		if err == nil {
			return os.NewFile(uintptr(handle), address), nil
		}
		if err != windows.ERROR_PIPE_BUSY {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Wait up to a tenth of a second (the call takes milliseconds) for an
		// instance, then look at ctx again.
		waitNamedPipe.Call(uintptr(unsafe.Pointer(name)), 100)
	}
}
