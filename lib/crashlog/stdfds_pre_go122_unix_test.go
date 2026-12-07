//go:build !windows && !go1.22

package crashlog

// Before Go 1.22 the runtime leaves closed fds 0-2 for reserveStdFds to claim.
const runtimeReservesStdFds = false
