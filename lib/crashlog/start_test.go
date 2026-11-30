package crashlog

import (
	"bytes"
	"log"
	"testing"
)

type setupCall struct {
	path    string
	owner   string
	version string
	logger  *log.Logger
}

func TestStart(t *testing.T) {
	const stdoutWarning = `WARNING: CrashLogFile is ignored because LogFile is "os.stdout". The two settings can't be used together.` + "\n"
	const stdioWarning = "WARNING: CrashLogFile is ignored because standard input, output or error was closed when Silver started.\n"
	cases := []struct {
		name          string
		opts          Options
		stdFdsMissing bool
		wantCall      bool
		wantLog       string
	}{
		{"path set", Options{Path: "crash.log", Owner: "svcuser", Version: "9.8.7"}, false, true, ""},
		{"path set without owner", Options{Path: "crash.log", Version: "9.8.7"}, false, true, ""},
		{"path set, stderr in use", Options{Path: "crash.log", StderrInUse: true}, false, false, stdoutWarning},
		{"path set, std fd closed at start", Options{Path: "crash.log"}, true, false, stdioWarning},
		{"path set, stderr in use and std fd closed", Options{Path: "crash.log", StderrInUse: true}, true, false, stdoutWarning},
		{"no path", Options{Owner: "svcuser"}, false, false, ""},
		{"no path, stderr in use", Options{StderrInUse: true}, false, false, ""},
		{"no path, std fd closed at start", Options{}, true, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls []setupCall
			origSetup := setupFunc
			setupFunc = func(path, owner, version string, logger *log.Logger) {
				calls = append(calls, setupCall{path, owner, version, logger})
			}
			t.Cleanup(func() { setupFunc = origSetup })
			origMissing := stdFdsMissing
			stdFdsMissing = tc.stdFdsMissing
			t.Cleanup(func() { stdFdsMissing = origMissing })

			var logBuf bytes.Buffer
			logger := log.New(&logBuf, "", 0)
			Start(tc.opts, logger)

			if got := logBuf.String(); got != tc.wantLog {
				t.Errorf("logged %q, want %q", got, tc.wantLog)
			}
			var want []setupCall
			if tc.wantCall {
				want = []setupCall{{tc.opts.Path, tc.opts.Owner, tc.opts.Version, logger}}
			}
			if len(calls) != len(want) || (len(want) == 1 && calls[0] != want[0]) {
				t.Errorf("setup calls = %+v, want %+v", calls, want)
			}
		})
	}
}
