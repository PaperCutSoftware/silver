//go:build !windows && !go1.22
// +build !windows,!go1.22

package main

// Before Go 1.22 the runtime leaves closed fds 0-2 for Silver to detect.
const runtimeReservesStdFds = false
