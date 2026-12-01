//go:build windows

// Command stressworker owns one hidden-check process tree in a Windows job.
package main

import (
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type spec struct {
	Command      string   `json:"command"`
	Args         []string `json:"args"`
	Cwd          string   `json:"cwd"`
	Milliseconds float64  `json:"milliseconds"`
	Result       string   `json:"result"`
}
type outcome struct {
	Code       uint32 `json:"code"`
	Cutoff     bool   `json:"cutoff"`
	TreeExited bool   `json:"treeExited"`
}

// Layout documented for JOBOBJECT_BASIC_ACCOUNTING_INFORMATION.
type accounting struct {
	TotalUser, TotalKernel, PeriodUser, PeriodKernel int64
	PageFaults, Total, Active, Terminated            uint32
}

func run(s spec) (out outcome, err error) {
	if s.Milliseconds <= 0 || s.Milliseconds > float64((24*time.Hour)/time.Millisecond) {
		return out, fmt.Errorf("invalid worker budget")
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return out, err
	}
	defer windows.CloseHandle(job)
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return out, err
	}
	exe, err := exec.LookPath(s.Command)
	if err != nil {
		return out, err
	}
	application, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return out, err
	}
	args := []string{syscall.EscapeArg(exe)}
	for _, a := range s.Args {
		args = append(args, syscall.EscapeArg(a))
	}
	command, err := windows.UTF16PtrFromString(strings.Join(args, " "))
	if err != nil {
		return out, err
	}
	cwd, err := windows.UTF16PtrFromString(s.Cwd)
	if err != nil {
		return out, err
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		return out, err
	}
	defer null.Close()
	var handles [3]windows.Handle
	for i, h := range []uintptr{null.Fd(), os.Stdout.Fd(), os.Stderr.Fd()} {
		if err = windows.DuplicateHandle(windows.CurrentProcess(), windows.Handle(h), windows.CurrentProcess(), &handles[i], 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
			return out, err
		}
		defer windows.CloseHandle(handles[i])
	}
	startup := windows.StartupInfo{Flags: windows.STARTF_USESTDHANDLES, StdInput: handles[0], StdOutput: handles[1], StdErr: handles[2]}
	startup.Cb = uint32(unsafe.Sizeof(startup))
	var process windows.ProcessInformation
	if err = windows.CreateProcess(application, command, nil, nil, true, windows.CREATE_SUSPENDED|windows.CREATE_NO_WINDOW, nil, cwd, &startup, &process); err != nil {
		return out, err
	}
	defer windows.CloseHandle(process.Process)
	defer windows.CloseHandle(process.Thread)
	if err = windows.AssignProcessToJobObject(job, process.Process); err != nil {
		windows.TerminateProcess(process.Process, 1)
		windows.WaitForSingleObject(process.Process, 10000)
		return out, err
	}
	if _, err = windows.ResumeThread(process.Thread); err != nil {
		windows.TerminateJobObject(job, 1)
		return out, err
	}
	fmt.Fprintf(os.Stderr, "STRESSWORKER_CHILD_STARTED pid=%d at=%s\n", process.ProcessId, time.Now().UTC().Format(time.RFC3339Nano))
	deadline := time.Now().Add(time.Duration(s.Milliseconds * float64(time.Millisecond)))
	cancel := make(chan struct{})
	go func() {
		var b [1]byte
		if n, err := os.Stdin.Read(b[:]); n > 0 || err != nil {
			close(cancel)
		}
	}()
	terminated := false
	for {
		state, waitErr := windows.WaitForSingleObject(process.Process, 0)
		if waitErr != nil {
			return out, waitErr
		}
		var a accounting
		if err = windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&a)), uint32(unsafe.Sizeof(a)), nil); err != nil {
			return out, err
		}
		if state == windows.WAIT_OBJECT_0 && a.Active == 0 {
			out.TreeExited = true
			break
		}
		select {
		case <-cancel:
			out.Cutoff = true
		default:
		}
		if !terminated && (out.Cutoff || !time.Now().Before(deadline)) {
			out.Cutoff = true
			terminated = true
			if err = windows.TerminateJobObject(job, 1); err != nil {
				return out, err
			}
			deadline = time.Now().Add(10 * time.Second)
		}
		if terminated && !time.Now().Before(deadline) {
			return out, fmt.Errorf("owned process tree did not signal exit")
		}
		time.Sleep(20 * time.Millisecond)
	}
	err = windows.GetExitCodeProcess(process.Process, &out.Code)
	return out, err
}
func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: stressworker <spec.json>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	var s spec
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	var out outcome
	if err == nil {
		out, err = run(s)
	}
	if err == nil {
		var data []byte
		data, err = json.Marshal(out)
		if err == nil {
			err = os.WriteFile(s.Result, data, 0600)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "stressworker:", err)
		os.Exit(1)
	}
}
