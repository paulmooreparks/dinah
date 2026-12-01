package localstream

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func checkPeerUID(fd int) error {
	credential, err := unix.GetsockoptUcred(fd, unix.SOL_SOCKET, unix.SO_PEERCRED)
	if err != nil {
		return err
	}
	if credential.Uid != uint32(os.Geteuid()) {
		return errors.New("relay peer belongs to another user")
	}
	return nil
}
