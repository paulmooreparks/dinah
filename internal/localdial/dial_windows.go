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
	"runtime"
	"strings"
	"sync"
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
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS, 0)
		if err == nil {
			return &pipe{handle: handle}, nil
		}
		if err != windows.ERROR_PIPE_BUSY {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Wait up to a tenth of a second (the call takes milliseconds) for an
		// instance, then look at ctx again.
		ok, _, waitErr := waitNamedPipe.Call(uintptr(unsafe.Pointer(name)), 100)
		if ok == 0 && waitErr != windows.ERROR_SEM_TIMEOUT && waitErr != windows.ERROR_PIPE_BUSY {
			return nil, waitErr
		}
	}
}

// A pipe serializes each direction independently. mu covers issuing I/O and
// starting close, so no request can be issued after cancellation. Each request
// owns a manual-reset event and a pinned OVERLAPPED and buffer until completion.
// https://learn.microsoft.com/en-us/windows/win32/ipc/synchronous-and-overlapped-input-and-output
type pipe struct {
	handle          windows.Handle
	readMu, writeMu sync.Mutex
	mu              sync.Mutex
	closed          bool
	pending         sync.WaitGroup
	closeOnce       sync.Once
	closeErr        error
}

func (p *pipe) Read(b []byte) (int, error) {
	p.readMu.Lock()
	defer p.readMu.Unlock()
	return p.transfer(b, false)
}

func (p *pipe) Write(b []byte) (int, error) {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	return p.transfer(b, true)
}

func (p *pipe) transfer(b []byte, write bool) (int, error) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return 0, os.ErrClosed
	}
	if len(b) == 0 {
		p.mu.Unlock()
		return 0, nil
	}
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		p.mu.Unlock()
		return 0, err
	}
	o := &windows.Overlapped{HEvent: event}
	var pinned runtime.Pinner
	pinned.Pin(o)
	pinned.Pin(&b[0])
	p.pending.Add(1)
	defer p.pending.Done()
	defer windows.CloseHandle(event)
	defer pinned.Unpin()
	var count uint32
	if write {
		err = windows.WriteFile(p.handle, b, &count, o)
	} else {
		err = windows.ReadFile(p.handle, b, &count, o)
	}
	p.mu.Unlock()
	if err == windows.ERROR_IO_PENDING {
		err = windows.GetOverlappedResult(p.handle, o, &count, true)
	}
	if err == windows.ERROR_OPERATION_ABORTED {
		err = os.ErrClosed
	} else if !write && (err == windows.ERROR_BROKEN_PIPE || err == windows.ERROR_PIPE_NOT_CONNECTED || err == windows.ERROR_HANDLE_EOF || err == nil && count == 0) {
		err = io.EOF
	}
	return int(count), err
}

// Close cancels all requests and joins them before closing their shared handle.
// CancelIoEx requests cancellation but does not itself wait for completion.
// https://learn.microsoft.com/en-us/windows/win32/api/ioapiset/nf-ioapiset-cancelioex
func (p *pipe) Close() error {
	p.closeOnce.Do(func() {
		p.mu.Lock()
		p.closed = true
		err := windows.CancelIoEx(p.handle, nil)
		p.mu.Unlock()
		p.pending.Wait()
		p.closeErr = windows.CloseHandle(p.handle)
		if err != nil && err != windows.ERROR_NOT_FOUND {
			p.closeErr = errors.Join(err, p.closeErr)
		}
	})
	return p.closeErr
}
