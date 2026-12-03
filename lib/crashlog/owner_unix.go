//go:build !windows

package crashlog

import (
	"os"
	"os/user"
	"strconv"
)

// changeOwner gives the open file f to the user owner.
func changeOwner(f *os.File, owner string) error {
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
	return f.Chown(uid, gid)
}
