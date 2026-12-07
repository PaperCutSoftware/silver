//go:build !windows && go1.22
// +build !windows,go1.22

package main

// From Go 1.22 the runtime reopens closed fds 0-2 on /dev/null before package
// init, so Silver sees no missing stdio and keeps crash capture enabled.
const runtimeReservesStdFds = true
