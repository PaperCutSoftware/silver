//go:build !windows && go1.22

package crashlog

// From Go 1.22 the runtime reopens closed fds 0-2 on /dev/null before package
// init, so reserveStdFds never sees them missing.
const runtimeReservesStdFds = true
