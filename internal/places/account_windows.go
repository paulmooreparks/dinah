package places

import "golang.org/x/sys/windows"

// AccountHome is the account's own profile folder, FOLDERID_Profile, as
// Windows keeps it for the signed-in account. Unlike UserHome it does not
// follow USERPROFILE, so a program whose environment moves the person's
// folders still learns whose account it runs under.
// https://learn.microsoft.com/windows/win32/shell/knownfolderid
func AccountHome() (string, error) {
	return placeFixed("the account's profile folder", func() (string, error) {
		return windows.KnownFolderPath(windows.FOLDERID_Profile, 0)
	})
}
