//go:build !windows

package crashlog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

const reserveFdsEnv = "SILVER_TEST_RESERVE_FDS"

func init() {
	helperModes[reserveFdsEnv] = reserveStdFdsHelper
}

func TestReserveStdFds(t *testing.T) {
	cases := []struct {
		name   string
		closed []int
	}{
		{"all open", nil},
		{"stdin closed", []int{0}},
		{"stderr closed", []int{2}},
		{"stdout and stderr closed", []int{1, 2}},
		{"all closed", []int{0, 1, 2}},
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			out := filepath.Join(dir, "result")
			// Open fds point at a regular file, never /dev/null.
			stdio, err := os.Create(filepath.Join(dir, "stdio"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = stdio.Close() }()
			files := []uintptr{stdio.Fd(), stdio.Fd(), stdio.Fd()}
			for _, fd := range tc.closed {
				files[fd] = ^uintptr(0) // closed in the child
			}
			env := append(os.Environ(), reserveFdsEnv+"="+out)
			pid, err := syscall.ForkExec(exe, []string{exe}, &syscall.ProcAttr{Env: env, Files: files})
			if err != nil {
				t.Fatalf("starting helper: %v", err)
			}
			var ws syscall.WaitStatus
			if _, err := syscall.Wait4(pid, &ws, 0, nil); err != nil || !ws.Exited() || ws.ExitStatus() != 0 {
				t.Fatalf("helper failed: status=%v err=%v", ws, err)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("missing=%v\n", len(tc.closed) > 0 && !runtimeReservesStdFds)
			for fd := 0; fd <= 2; fd++ {
				state := "inherited"
				for _, c := range tc.closed {
					if c == fd {
						state = "devnull"
					}
				}
				want += fmt.Sprintf("%d %s\n", fd, state)
			}
			if got := string(data); got != want {
				t.Errorf("got:\n%swant:\n%s", got, want)
			}
		})
	}
}

// The subprocess body for TestReserveStdFds.
// reports stdFdsMissing and what fds 0-2 refer to after package init
func reserveStdFdsHelper(out string) {
	var devNull unix.Stat_t
	if err := unix.Stat(os.DevNull, &devNull); err != nil {
		os.Exit(3)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "missing=%v\n", stdFdsMissing)
	for fd := 0; fd <= 2; fd++ {
		state := "inherited"
		var st unix.Stat_t
		if err := unix.Fstat(fd, &st); err != nil {
			state = "closed"
		} else if st.Dev == devNull.Dev && st.Ino == devNull.Ino {
			state = "devnull"
		}
		fmt.Fprintf(&b, "%d %s\n", fd, state)
	}
	if err := os.WriteFile(out, []byte(b.String()), 0o644); err != nil {
		os.Exit(4)
	}
	os.Exit(0)
}
