package places

import "golang.org/x/sys/windows"

// userProgramFolder is the person's own program folder,
// FOLDERID_UserProgramFiles, created when it is not there yet.
func userProgramFolder() (string, error) {
	return placeFixed("the person's program folder", func() (string, error) {
		return windows.KnownFolderPath(windows.FOLDERID_UserProgramFiles, windows.KF_FLAG_CREATE)
	})
}

// StartMenuPrograms is the Programs folder of the person's Start menu,
// FOLDERID_Programs.
func StartMenuPrograms() (string, error) {
	return placeFixed("the Start menu's Programs folder", func() (string, error) {
		return windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	})
}
