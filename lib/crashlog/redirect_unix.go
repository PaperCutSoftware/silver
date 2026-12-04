//go:build !windows

package crashlog

import (
	"log"
	"os"
	"runtime"

	"golang.org/x/sys/unix"
)

// initStderr keeps the original os.Stderr reachable so its finalizer never
// closes fd 2, which now holds the crash log.
var initStderr *os.File

// setCrashOutput sends the Go runtime's crash output (fd 2) to f, while
// os.Stderr and the standard logger keep writing to the original stderr.
// Must be called at most once.
func setCrashOutput(f *os.File) error {
	fd := int(f.Fd())
	if fd == unix.Stderr {
		return nil
	}

	dup, err := retryEINTR(func() (int, error) {
		return unix.FcntlInt(uintptr(unix.Stderr), unix.F_DUPFD_CLOEXEC, 3)
	})
	if err != nil {
		return err
	}
	if _, err := retryEINTR(func() (int, error) {
		return 0, unix.Dup2(fd, unix.Stderr)
	}); err != nil {
		_ = unix.Close(dup)
		return err
	}
	runtime.KeepAlive(f)

	initStderr, os.Stderr = os.Stderr, os.NewFile(uintptr(dup), os.Stderr.Name())
	log.SetOutput(os.Stderr)
	return nil
}

func retryEINTR(call func() (int, error)) (int, error) {
	for {
		n, err := call()
		if err != unix.EINTR {
			return n, err
		}
	}
}
