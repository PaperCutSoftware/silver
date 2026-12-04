//go:build !windows

package crashlog

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// safeOpenFlags stop the crash log from being redirected elsewhere by a
// symbolic link, and stop Silver hanging at startup if a FIFO is put in its place.
const safeOpenFlags = unix.O_NOFOLLOW | unix.O_NONBLOCK

func hardLinkCount(fi os.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Nlink)
	}
	return 1
}
