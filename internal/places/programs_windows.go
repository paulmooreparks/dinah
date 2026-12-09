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
func StartMenuPrograms() (string, error) { return startMenuPrograms(0) }

// StartMenuProgramsCreating is StartMenuPrograms, with the folder made when it
// is not there yet (KF_FLAG_CREATE).
func StartMenuProgramsCreating() (string, error) {
	return startMenuPrograms(windows.KF_FLAG_CREATE)
}

func startMenuPrograms(flags uint32) (string, error) {
	return placeFixed("the Start menu's Programs folder", func() (string, error) {
		return windows.KnownFolderPath(windows.FOLDERID_Programs, flags)
	})
}
