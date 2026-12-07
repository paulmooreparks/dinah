package main

import (
	"path/filepath"
	"testing"
)

// The lock belongs to the state folder, however the folder was said: a
// program an agent starts from the window has the home variable set to the
// person's own folder, and a window started that way must meet the lock of
// the window already open (10 November 2026).
func TestInstanceIDIsTheSameForTheOwnFolderHoweverItIsSaid(t *testing.T) {
	own := t.TempDir()
	useAccountHome(t, own)
	t.Setenv("HOME", own)
	t.Setenv("USERPROFILE", own)

	t.Setenv(product.HomeVar(), "")
	plain := instanceID()
	if plain != product.InstanceLock {
		t.Fatalf("with no home variable the lock is %q, want %q", plain, product.InstanceLock)
	}
	t.Setenv(product.HomeVar(), filepath.Join(own, product.HomeFolder))
	if got := instanceID(); got != plain {
		t.Fatalf("the home variable saying the own folder gave the lock %q, want %q", got, plain)
	}
	t.Setenv(product.HomeVar(), filepath.Join(own, "elsewhere"))
	if got := instanceID(); got == plain {
		t.Fatalf("another state folder shares the own folder's lock %q", got)
	}
}

// A test that moves the person's folder variables (HOME, USERPROFILE) to a
// folder of its own writes to a state folder of its own, so its window must
// not meet the lock of the person's window. On 6 December 2026 a test window
// whose state folder was <sandbox>/<home folder> took the plain lock and
// signalled the person's running window, because the lock compared the state
// folder with the person's folder as those variables gave it. Only the
// account's own folder, as the system keeps it, makes the plain lock.
func TestInstanceIDOfAWindowWithItsOwnProfileFoldersIsNotThePersons(t *testing.T) {
	account, sandbox := t.TempDir(), t.TempDir()
	useAccountHome(t, account)
	t.Setenv("HOME", sandbox)
	t.Setenv("USERPROFILE", sandbox)

	t.Setenv(product.HomeVar(), "")
	if got := instanceID(); got == product.InstanceLock {
		t.Fatalf("a window whose state folder is under a moved profile took the person's lock %q", got)
	}
	t.Setenv(product.HomeVar(), filepath.Join(sandbox, product.HomeFolder))
	if got := instanceID(); got == product.InstanceLock {
		t.Fatalf("a window whose home variable is <sandbox>/%s took the person's lock %q", product.HomeFolder, got)
	}
	t.Setenv(product.HomeVar(), filepath.Join(account, product.HomeFolder))
	if got := instanceID(); got != product.InstanceLock {
		t.Fatalf("the account's own state folder gave the lock %q, want %q", got, product.InstanceLock)
	}
}

// useAccountHome makes the account's own folder, as the system keeps it, the
// folder dir for the test.
func useAccountHome(t *testing.T, dir string) {
	t.Helper()
	old := accountHome
	accountHome = func() (string, error) { return dir, nil }
	t.Cleanup(func() { accountHome = old })
}

func TestUnknownOption(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		option  string
		unknown bool
	}{
		{[]string{"window.exe"}, "", false},
		{[]string{"window.exe", "--no-such-option", "x"}, "--no-such-option", true},
		{[]string{"window.exe", "-x"}, "-x", true},
		{[]string{"window.exe", "notes.txt"}, "", false},
	} {
		option, unknown := unknownOption(tc.args)
		if option != tc.option || unknown != tc.unknown {
			t.Errorf("unknownOption(%q) = %q, %v; want %q, %v", tc.args, option, unknown, tc.option, tc.unknown)
		}
	}
}
