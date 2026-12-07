//go:build !windows

package places

import "os/user"

// AccountHome is the account's own home folder as the system's account
// database gives it (os/user). Unlike UserHome it does not follow HOME, so a
// program whose environment moves the person's folders still learns whose
// account it runs under.
func AccountHome() (string, error) {
	return placeFixed("the account's home folder", func() (string, error) {
		u, err := user.Current()
		if err != nil {
			return "", err
		}
		return u.HomeDir, nil
	})
}
