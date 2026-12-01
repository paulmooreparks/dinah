package localstream

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func checkPeerUID(fd int) error {
	credential, err := unix.GetsockoptXucred(fd, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return err
	}
	if credential.Uid != uint32(os.Geteuid()) {
		return errors.New("relay peer belongs to another user")
	}
	return nil
}
