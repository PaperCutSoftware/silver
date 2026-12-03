package crashlog

import (
	"errors"
	"os"
	"testing"
)

// the environment variable that switches the test binary
// into crash-helper mode (see TestHelperCrash).
const crashHelperEnv = "SILVER_CRASH_HELPER"

var errRedirectNotStubbed = errors.New("setCrashOutputFunc not stubbed in test")

// helperModes maps an environment variable to a subprocess body that runs
// instead of the tests when the variable is set. Platform test files add more.
var helperModes = map[string]func(value string){}

func TestMain(m *testing.M) {
	for env, run := range helperModes {
		if v := os.Getenv(env); v != "" {
			run(v)
			return
		}
	}

	// Prevent unit tests from redirecting the test runner's standard error.
	// Only isolated crash subprocesses should perform real redirection.
	if os.Getenv(crashHelperEnv) == "" {
		setCrashOutputFunc = func(f *os.File) error { return errRedirectNotStubbed }
	}
	os.Exit(m.Run())
}
