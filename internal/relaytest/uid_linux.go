// Package relaytest supplies isolated Linux fixtures for relay UID tests.
package relaytest

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

const OtherUID = 65534

// Directory creates a fixture directly below the system temporary directory so
// a parent directory supplied by go test cannot mask the permissions under test.
func Directory(t *testing.T, mode os.FileMode) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "relay-uid-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
	return dir
}

// RunOtherUID executes only the caller's helper test under a numeric UID. It
// copies the test binary into a traversable fixture because go test's own build
// directory may be private. No host account or group is created or changed.
func RunOtherUID(t *testing.T, mode, address, token string) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("requires an isolated root-owned Linux container to switch UID")
	}
	dir := Directory(t, 0755)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	program := filepath.Join(dir, "uid-test")
	destination, err := os.OpenFile(program, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(destination, source)
	closeErr := destination.Close()
	if copyErr != nil {
		t.Fatal(copyErr)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if err := os.Chmod(program, 0755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(program, "-test.run=^TestOtherUIDHelper$", "-test.v", "-test.timeout=10s")
	command.Env = append(os.Environ(), "RELAY_TEST_UID_MODE="+mode, "RELAY_TEST_UID_ADDRESS="+address, "RELAY_TEST_UID_TOKEN="+token)
	command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: OtherUID, Gid: OtherUID}}
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("UID %d fixture failed: %v\n%s", OtherUID, err, out)
	} else {
		t.Logf("UID %d fixture: %s", OtherUID, out)
	}
}
