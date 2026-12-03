//go:build !windows

package crashlog

import (
	"os"

	"golang.org/x/sys/unix"
)

// redirectStderrImpl routes standard error output to the crash file descriptor.
func redirectStderrImpl(f *os.File) error {
	fd := int(f.Fd())
	// Skip redirection if standard error is already mapped to the target crash file.
	if fd == 2 {
		return nil
	}
	// A signal arriving mid-call would otherwise leave crash output going to
	// the original stderr, so try again rather than give up on the crash log.
	for {
		err := unix.Dup2(fd, 2)
		if err != unix.EINTR {
			return err
		}
	}
}
