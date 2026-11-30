//go:build windows
// +build windows

package crashlog

// changeOwner is a no-op on Windows.
func changeOwner(name, owner string) error { return nil }
