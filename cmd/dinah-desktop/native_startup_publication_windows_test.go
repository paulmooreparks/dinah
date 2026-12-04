package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Windows documents that a read handle without FILE_SHARE_DELETE prevents
// replacement. Read/write sharing still permits an existing writer to publish.
// https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilew
func TestNativeStartupPublicationWithReadHandle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "entry.json")
	p := &nativeStartupProbe{path: path, began: time.Now(), phases: map[string]float64{}, calls: map[string]nativeStartupCall{}, ready: &NativeStartupReport{UIStateReady: true, ShellDirectoryReady: true, DirectoryReady: true, StartScreenHidden: true, Visibility: "visible"}}
	t.Cleanup(p.close)
	if err := p.write(); err != nil {
		t.Fatal(err)
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)
	a := &App{nativeStartup: p}
	if err = a.ReportNativeStartup(NativeStartupReport{UIStateReady: true, LayoutSettled: true, ShellDirectoryReady: true, DirectoryReady: true, StartScreenHidden: true, Visibility: "visible"}); err != nil {
		t.Fatalf("full readiness publication failed while a read handle remained open: %v", err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Ready NativeStartupReport `json:"ready"`
	}
	if err = json.Unmarshal(body, &result); err != nil || !result.Ready.LayoutSettled {
		t.Fatal("full readiness did not replace the early receipt", err)
	}
}
