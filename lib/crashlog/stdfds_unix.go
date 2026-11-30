//go:build !windows
// +build !windows

package crashlog

import (
	"os"

	"golang.org/x/sys/unix"
)

// reserveStdFds checks for missing standard I/O descriptors (stdin, stdout, stderr)
// during package initialization.
//
// When daemon supervisors launch a service with standard streams closed, the
// operating system can assign descriptors 0, 1, or 2 to internal runtime sockets.
// Replacing standard error under those conditions would corrupt runtime operations.
// This check claims missing standard descriptors with /dev/null and flags missing
// descriptors so Start can safely disable redirection.
// This logic reflects what Go 1.22+ does at startup.
func reserveStdFds() (missing bool) {
	for fd := 0; fd <= 2; fd++ {
		if _, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); err != unix.EBADF {
			continue
		}
		missing = true
		// Ensure missing standard streams are claimed by /dev/null before user files
		// or network sockets can occupy descriptors 0, 1, or 2.
		if nfd, err := unix.Open(os.DevNull, unix.O_RDWR, 0); err == nil && nfd != fd {
			_ = unix.Close(nfd)
		}
	}
	return missing
}
