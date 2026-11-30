//go:build !windows
// +build !windows

package crashlog

import (
	"os"
	"os/user"
	"strconv"
)

// changeOwner gives the file at name to the user owner.
func changeOwner(name, owner string) error {
	u, err := user.Lookup(owner)
	if err != nil {
		return err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return err
	}
	return os.Chown(name, uid, gid)
}
