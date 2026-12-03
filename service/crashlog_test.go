package main

import (
	"bytes"
	stdcontext "context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/papercutsoftware/silver/lib/crashlog"
	"github.com/papercutsoftware/silver/lib/logging"
	"github.com/papercutsoftware/silver/service/svcutil"
)

// Integration tests verifying that service crash capture operates without
// intercepting or misdirecting the logs of managed child processes.

// runMainEnv instructs the test binary to execute the real Silver startup sequence,
// allowing integration tests to run the full service lifecycle.
const runMainEnv = "SILVER_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

const closedStdioWarning = "WARNING: CrashLogFile is ignored because standard input, output or error was closed when Silver started."

const (
	crashHelperEnv       = "SILVER_CRASHCAPTURE_HELPER" // "runtask" or "child"
	crashHelperDirEnv    = "SILVER_CRASHCAPTURE_DIR"
	crashChildStdoutLine = "crashcapture-child-stdout-7f3a"
	crashChildStderrLine = "crashcapture-child-stderr-9b1c"
)

// Ensure that the child process will still write into the standard Logfile.
func TestCrashCapture_ChildOutputStaysInLogFile(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := stdcontext.WithTimeout(stdcontext.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperCrashCapture$")
	cmd.Env = append(os.Environ(), crashHelperEnv+"=runtask", crashHelperDirEnv+"="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("helper failed: %v; output:\n%s", err, out)
	}

	logData, err := os.ReadFile(filepath.Join(dir, "service.log"))
	if err != nil {
		t.Fatalf("reading LogFile: %v", err)
	}
	for _, want := range []string{
		"Crash output enabled: " + filepath.Join(dir, "crash.log"), // proves the real redirect ran
		": STDOUT|" + crashChildStdoutLine,
		": STDERR|" + crashChildStderrLine,
	} {
		if !strings.Contains(string(logData), want) {
			t.Errorf("LogFile does not contain %q; LogFile:\n%s", want, logData)
		}
	}
	startHeader := regexp.MustCompile(`^\n--- Silver started at [^\n]+ \(pid \d+, version 1\.2\.3-helper\) ---\n$`)
	if crashData, _ := os.ReadFile(filepath.Join(dir, "crash.log")); !startHeader.Match(crashData) {
		t.Errorf("crash log = %q, want only a start header", crashData)
	}
}

// Subprocess helper for the test above.
func TestHelperCrashCapture(t *testing.T) {
	switch os.Getenv(crashHelperEnv) {
	case "runtask":
		dir := os.Getenv(crashHelperDirEnv)
		logger := logging.NewFileLogger(filepath.Join(dir, "service.log"), "", "")
		crashlog.Start(crashlog.Options{Path: filepath.Join(dir, "crash.log"), Version: "1.2.3-helper"}, logger)

		os.Setenv(crashHelperEnv, "child") // inherited by the task
		exitCode, err := svcutil.ExecuteTask(nil, svcutil.TaskConfig{
			Path:        os.Args[0],
			Args:        []string{"-test.run=^TestHelperCrashCapture$"},
			Logger:      logger,
			ErrorLogger: logger,
		})
		logging.CloseAllOpenFileLoggers()
		if err != nil || exitCode != 0 {
			fmt.Printf("ExecuteTask: exitCode=%d err=%v\n", exitCode, err)
			os.Exit(3)
		}
		os.Exit(0)
	case "child":
		fmt.Fprintln(os.Stdout, crashChildStdoutLine)
		fmt.Fprintln(os.Stderr, crashChildStderrLine)
		os.Exit(0)
	}
}

func TestStartCrashLog_ConsoleMode(t *testing.T) {
	const consoleWarning = `WARNING: CrashLogFile is ignored because LogFile is "os.stdout". The two settings can't be used together.` + "\n"
	// Only cases where crashlog.Start doesn't redirect this process's stderr.
	cases := []struct {
		name        string
		path        string
		consoleMode bool
		wantLog     string
	}{
		{"console mode with crash log", "crash.log", true, consoleWarning},
		{"console mode without crash log", "", true, ""},
		{"file mode without crash log", "", false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			startCrashLog(crashlog.Options{Path: tc.path}, tc.consoleMode, log.New(&buf, "", 0))
			if got := buf.String(); got != tc.wantLog {
				t.Errorf("logged %q, want %q", got, tc.wantLog)
			}
		})
	}
}
