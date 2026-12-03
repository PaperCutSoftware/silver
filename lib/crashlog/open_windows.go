package crashlog

import "os"

// safeOpenFlags is empty on Windows, which has no equivalent open flags. The
// crash log should be kept in a directory only administrators can write to.
const safeOpenFlags = 0

// hardLinkCount is not checked on Windows.
func hardLinkCount(fi os.FileInfo) uint64 { return 1 }
