// SILVER - Service Wrapper
//
// Copyright (c) 2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.
package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// resolveExecPath pins bare executable names found in Silver's own install directory
// to an explicit path so Go 1.19+ exec.ErrDot does not block legacy configs without
// disabling ErrDot for PATH lookups or trusting the current working directory.
func resolveExecPath(p, installDir string) string {
	return resolveExecPathForOS(p, installDir, runtime.GOOS)
}

func resolveExecPathForOS(p, installDir, goos string) string {
	if installDir == "" || !isBareExecName(p) {
		return p
	}
	candidates := []string{filepath.Join(installDir, p)}
	// Windows configs may omit the .exe suffix for binaries located next to Silver.
	if goos == "windows" && !strings.EqualFold(filepath.Ext(p), ".exe") {
		candidates = append(candidates, filepath.Join(installDir, p+".exe"))
	}
	for _, candidate := range candidates {
		if isRunnableFile(candidate, goos) {
			return candidate
		}
	}
	return p
}

func isBareExecName(p string) bool {
	if p == "" || p == "." || p == ".." {
		return false
	}
	if filepath.VolumeName(p) != "" {
		return false
	}
	// Check both POSIX and Windows separators so behavior is consistent across platforms and tests.
	if strings.ContainsAny(p, "/\\") {
		return false
	}
	// Guard Windows drive-relative paths (e.g. C:foo.exe) even when evaluated on non-Windows hosts.
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		return false
	}
	return true
}

func isRunnableFile(path, goos string) bool {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	if goos == "windows" {
		return true
	}
	// Require an executable bit on Unix so a data file cannot shadow a PATH binary.
	return fi.Mode().Perm()&0o111 != 0
}
