//go:build !windows

package logging

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
)

// umaskModifier serializes tests that change the process-wide umask, so they can coexist
// with tests that use t.Parallel().
type umaskModifier struct {
	sync.Mutex
	original int
}

var processUmask umaskModifier

// modifyUmask clears the umask until Revert is called.
func modifyUmask() *umaskModifier {
	processUmask.Lock()
	processUmask.original = syscall.Umask(0)
	return &processUmask
}

func (m *umaskModifier) Revert() {
	syscall.Umask(m.original)
	m.Unlock()
}

func TestFileLoggerWithDirPerm_CreatedDirPerms(t *testing.T) {
	// Clear the umask so the created dirs get exactly perm; otherwise e.g. umask 077 turns 0755
	// into 0700.
	u := modifyUmask()
	defer u.Revert()

	for _, perm := range []os.FileMode{0o700, 0o755} {
		t.Run(perm.String(), func(t *testing.T) {
			root := t.TempDir()
			lname := filepath.Join(root, "a", "b", "test.log")

			NewFileLoggerWithDirPerm(lname, "", 1024, 1, "", perm)
			CloseAllOpenFileLoggers()

			for _, dir := range []string{filepath.Join(root, "a"), filepath.Join(root, "a", "b")} {
				info, err := os.Stat(dir)
				if err != nil {
					t.Fatalf("Stat %s: %v", dir, err)
				}
				if got := info.Mode().Perm(); got != perm {
					t.Errorf("%s perm = %v, want %v", dir, got, perm)
				}
			}
			info, err := os.Stat(lname)
			if err != nil {
				t.Fatalf("Stat %s: %v", lname, err)
			}
			if got, want := info.Mode().Perm(), perm&^0o111; got != want {
				t.Errorf("log file perm = %v, want %v", got, want)
			}
		})
	}
}

func TestFileLoggerWithDirPerm_ExistingDirUntouched(t *testing.T) {
	u := modifyUmask()
	defer u.Revert()

	dir := filepath.Join(t.TempDir(), "existing")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	// Chmod isn't affected by the umask, so the dir is 0755 whatever it is.
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatalf("Chmod: %v", err)
	}

	NewFileLoggerWithDirPerm(filepath.Join(dir, "test.log"), "", 1024, 1, "", 0o700)
	CloseAllOpenFileLoggers()

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o755 {
		t.Errorf("existing dir perm = %v, want 0755", got)
	}
	// The log file is still owner-only, even though its dir is open to others.
	info, err = os.Stat(filepath.Join(dir, "test.log"))
	if err != nil {
		t.Fatalf("Stat log: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("log file perm = %v, want 0600", got)
	}
}
