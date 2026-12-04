package crashlog

import "os"

// changeOwner is a no-op on Windows.
func changeOwner(f *os.File, owner string) error { return nil }
