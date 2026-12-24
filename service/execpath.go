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
// to an explicit path on Windows only, so Go 1.19+ exec.ErrDot does not block legacy
// configs without disabling ErrDot for PATH lookups, trusting CWD, or changing Unix behavior.
func resolveExecPath(p, installDir string) string {
	return resolveExecPathForOS(p, installDir, runtime.GOOS)
}

func resolveExecPathForOS(p, installDir, goos string) string {
	// Unix never implicitly searched CWD in pre-Go-1.19 exec.LookPath, so keep bare names on PATH.
	if goos != "windows" || installDir == "" || !isBareExecName(p) {
		return p
	}
	for _, candidate := range windowsCandidates(installDir, p, windowsPathExts(os.Getenv("PATHEXT"))) {
		if isRegularFile(candidate) {
			return candidate
		}
	}
	return p
}

// windowsCandidates mirrors os/exec's findExecutable on Windows: when exts is
// non-empty, skip extensionless names so a non-runnable file in installDir
// cannot block a %PATH% lookup.
func windowsCandidates(installDir, p string, exts []string) []string {
	base := filepath.Join(installDir, p)
	// Match os/exec/lp_windows.go findExecutable: when PATHEXT yields no extensions
	// (e.g. PATHEXT=";"), check only the exact filename with no extension search.
	if len(exts) == 0 {
		return []string{base}
	}
	var candidates []string
	if filepath.Ext(p) != "" {
		candidates = append(candidates, base)
	}
	// Keep checking PATHEXT even when p has a dot so names like foo.app.exe resolve.
	for _, ext := range exts {
		candidates = append(candidates, base+ext)
	}
	return candidates
}

// windowsPathExts parses PATHEXT the same way as os/exec/lp_windows.go.
func windowsPathExts(pathExtEnv string) []string {
	if pathExtEnv == "" {
		return []string{".com", ".exe", ".bat", ".cmd"}
	}
	var exts []string
	for _, e := range strings.Split(strings.ToLower(pathExtEnv), ";") {
		if e == "" {
			continue
		}
		if e[0] != '.' {
			e = "." + e
		}
		exts = append(exts, e)
	}
	return exts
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

func isRegularFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}
