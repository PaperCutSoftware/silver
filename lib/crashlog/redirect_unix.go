//go:build !windows
// +build !windows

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
	return unix.Dup2(fd, 2)
}
