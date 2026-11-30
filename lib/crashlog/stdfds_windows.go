//go:build windows
// +build windows

package crashlog

// reserveStdFds is a no-op on Windows
// crash redirection swaps the process standard error handle directly
func reserveStdFds() (missing bool) { return false }
