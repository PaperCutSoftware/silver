package crashlog

import (
	"os"
	"runtime"

	"golang.org/x/sys/windows"
)

// setCrashOutput sends the Go runtime's crash output to f. os.Stderr keeps
// the original handle.
func setCrashOutput(f *os.File) error {
	proc := windows.CurrentProcess()
	var dup windows.Handle
	if err := windows.DuplicateHandle(proc, windows.Handle(f.Fd()), proc, &dup, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return err
	}
	runtime.KeepAlive(f)
	if err := windows.SetStdHandle(windows.STD_ERROR_HANDLE, dup); err != nil {
		windows.CloseHandle(dup)
		return err
	}
	return nil
}
