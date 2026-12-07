//go:build !windows
// +build !windows

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// serviceStartedLine identifies the initial startup entry in the service log,
// confirming the service reached a running state before receiving a shutdown signal.
var serviceStartedLine = regexp.MustCompile(`(?m)^\d{4}/\d\d/\d\d [\d:]+ Service 'silver' started\.$`)

var closedStdioCases = []struct {
	name   string
	closed []int
}{
	{"all open", nil},
	{"stderr closed", []int{2}},
	{"stdout and stderr closed", []int{1, 2}},
	{"all closed", []int{0, 1, 2}},
}

// Verify that when launched by process supervisors with closed standard streams,
// Silver writes its service log normally, disables crash capture safely,
// and responds cleanly to termination signals.
func TestCrashCapture_ClosedStdio(t *testing.T) {
	for _, tc := range closedStdioCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			res := runSilverWithClosedFds(t, dir, tc.closed)

			if !res.exited || res.status.ExitStatus() != 0 {
				t.Errorf("Silver did not stop cleanly: exited=%v status=%v; stdio:\n%s", res.exited, res.status, res.stdio)
			}
			serviceLog := readFileOrEmpty(t, filepath.Join(dir, "silver.log"))
			crashLog := readFileOrEmpty(t, filepath.Join(dir, "crash.log"))
			if !serviceStartedLine.MatchString(serviceLog) {
				t.Errorf("service log has no start line;\nservice log:\n%s\ncrash log:\n%s", serviceLog, crashLog)
			}
			if serviceStartedLine.MatchString(crashLog) || strings.Contains(crashLog, "Crash output enabled") {
				t.Errorf("service log lines leaked into crash log:\n%s", crashLog)
			}

			enabled := strings.Contains(serviceLog, "Crash output enabled: ")
			warned := strings.Contains(serviceLog, closedStdioWarning)
			if wantEnabled := len(tc.closed) == 0 || runtimeReservesStdFds; enabled != wantEnabled || warned == wantEnabled {
				t.Errorf("crash output enabled=%v warned=%v, want enabled=%v warned=%v; service log:\n%s",
					enabled, warned, wantEnabled, !wantEnabled, serviceLog)
			}
		})
	}
}

type silverResult struct {
	exited bool
	status syscall.WaitStatus
	stdio  string
}

// runSilverWithClosedFds executes a full service lifecycle under degraded
// stream conditions, testing startup, log output, and graceful shutdown.
func runSilverWithClosedFds(t *testing.T, dir string, closed []int) silverResult {
	t.Helper()
	exe := filepath.Join(dir, "silver")
	copyExecutable(t, exe)
	conf := `{
  "ServiceDescription": {"DisplayName": "Closed stdio test"},
  "ServiceConfig": {"LogFile": "${ServiceRoot}/silver.log", "CrashLogFile": "${ServiceRoot}/crash.log"}
}`
	if err := os.WriteFile(exe+".conf", []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}

	return runWithClosedFds(t, exe, []string{exe, "run"}, runMainEnv+"=1", dir, closed, func(proc *os.Process) {
		// Wait until the start line is flushed, wherever it ends up.
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if serviceStartedLine.MatchString(readFileOrEmpty(t, filepath.Join(dir, "silver.log"))) ||
				serviceStartedLine.MatchString(readFileOrEmpty(t, filepath.Join(dir, "crash.log"))) {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		// Allow the service framework time to register termination signal handlers
		// before sending a stop signal.
		time.Sleep(500 * time.Millisecond)
		_ = proc.Signal(syscall.SIGTERM)
	})
}

// runWithClosedFds starts exe with the given std fds closed and the others on
// a file in dir, calls interact (if set), then waits up to 20s for it to exit.
func runWithClosedFds(t *testing.T, exe string, args []string, extraEnv, dir string, closed []int, interact func(*os.Process)) silverResult {
	t.Helper()
	stdioPath := filepath.Join(dir, "stdio.out")
	stdio, err := os.Create(stdioPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stdio.Close() }()
	files := []uintptr{stdio.Fd(), stdio.Fd(), stdio.Fd()}
	for _, fd := range closed {
		files[fd] = ^uintptr(0) // closed in the child
	}

	env := append(os.Environ(), extraEnv)
	pid, err := syscall.ForkExec(exe, args, &syscall.ProcAttr{Dir: dir, Env: env, Files: files})
	if err != nil {
		t.Fatalf("starting %s: %v", exe, err)
	}
	proc, _ := os.FindProcess(pid)
	if interact != nil {
		interact(proc)
	}

	done := make(chan *os.ProcessState, 1)
	go func() {
		st, _ := proc.Wait()
		done <- st
	}()
	var res silverResult
	select {
	case st := <-done:
		if st != nil {
			res.status = st.Sys().(syscall.WaitStatus)
			res.exited = res.status.Exited()
		}
	case <-time.After(20 * time.Second):
		_ = proc.Kill()
		<-done
	}
	res.stdio = readFileOrEmpty(t, stdioPath)
	return res
}

func copyExecutable(t *testing.T, dst string) {
	t.Helper()
	src, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	// Block forks while dst is open for writing. Otherwise a parallel subtest's ForkExec can
	// inherit the write fd until its child execs, and exec'ing dst then fails with
	// ETXTBSY ("text file busy") on Linux. See golang.org/issue/22315.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

func readFileOrEmpty(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(fmt.Errorf("reading %s: %w", path, err))
	}
	return string(data)
}
