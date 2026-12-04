package antigravityagent

import "testing"

// The command line writes a Windows folder with a slash before its drive.
func TestFolderDropsTheSlashBeforeADrive(t *testing.T) {
	for in, want := range map[string]string{
		"/C:/Users/example/source/repos/studio": "C:/Users/example/source/repos/studio",
		"/c:":                                "c:",
		"C:/Users/example":                      "C:/Users/example",
		"/home/example/work":                    "/home/example/work",
		"":                                   "",
	} {
		if got := folder(in); got != want {
			t.Errorf("folder(%q) = %q, want %q", in, got, want)
		}
	}
}
