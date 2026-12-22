// SILVER - Service Wrapper
//
// Copyright (c) 2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.
package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestResolveExecPathForOS(t *testing.T) {
	installDir := t.TempDir()

	writeTestFile := func(name string, mode os.FileMode) {
		t.Helper()
		full := filepath.Join(installDir, name)
		if err := os.WriteFile(full, []byte("stub"), mode); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
		// Ensure exact permission bits regardless of process umask.
		if err := os.Chmod(full, mode); err != nil {
			t.Fatalf("chmod %s: %v", full, err)
		}
	}

	writeTestFile("updater", 0o755)
	writeTestFile("pc-edgenode-updater.exe", 0o755)
	writeTestFile("noexec", 0o644)
	if err := os.Mkdir(filepath.Join(installDir, "subdir"), 0o755); err != nil {
		t.Fatalf("mkdir subdir: %v", err)
	}

	tests := []struct {
		name       string
		input      string
		installDir string
		goos       string
		want       string
	}{
		{
			name:       "bare unix executable in install dir",
			input:      "updater",
			installDir: installDir,
			goos:       "linux",
			want:       filepath.Join(installDir, "updater"),
		},
		{
			name:       "bare windows executable in install dir",
			input:      "pc-edgenode-updater.exe",
			installDir: installDir,
			goos:       "windows",
			want:       filepath.Join(installDir, "pc-edgenode-updater.exe"),
		},
		{
			name:       "bare name missing from install dir stays unchanged",
			input:      "missing-tool",
			installDir: installDir,
			goos:       "linux",
			want:       "missing-tool",
		},
		{
			name:       "windows appends .exe when matching file exists",
			input:      "pc-edgenode-updater",
			installDir: installDir,
			goos:       "windows",
			want:       filepath.Join(installDir, "pc-edgenode-updater.exe"),
		},
		{
			name:       "unix does not append .exe",
			input:      "pc-edgenode-updater",
			installDir: installDir,
			goos:       "linux",
			want:       "pc-edgenode-updater",
		},
		{
			name:       "bare name matching directory stays unchanged",
			input:      "subdir",
			installDir: installDir,
			goos:       "linux",
			want:       "subdir",
		},
		{
			name:       "non-executable file ignored on unix",
			input:      "noexec",
			installDir: installDir,
			goos:       "linux",
			want:       "noexec",
		},
		{
			name:       "non-executable mode still resolves on windows",
			input:      "noexec",
			installDir: installDir,
			goos:       "windows",
			want:       filepath.Join(installDir, "noexec"),
		},
		{
			name:       "dot-slash relative path unchanged",
			input:      "./updater",
			installDir: installDir,
			goos:       "linux",
			want:       "./updater",
		},
		{
			name:       "windows relative path unchanged",
			input:      `.\updater.exe`,
			installDir: installDir,
			goos:       "windows",
			want:       `.\updater.exe`,
		},
		{
			name:       "subdirectory path unchanged",
			input:      "v1/updater",
			installDir: installDir,
			goos:       "linux",
			want:       "v1/updater",
		},
		{
			name:       "glob path unchanged",
			input:      "v*/updater",
			installDir: installDir,
			goos:       "linux",
			want:       "v*/updater",
		},
		{
			name:       "absolute path unchanged",
			input:      filepath.Join(installDir, "updater"),
			installDir: installDir,
			goos:       "linux",
			want:       filepath.Join(installDir, "updater"),
		},
		{
			name:       "windows drive-relative path unchanged",
			input:      "C:updater.exe",
			installDir: installDir,
			goos:       "windows",
			want:       "C:updater.exe",
		},
		{
			name:       "empty path unchanged",
			input:      "",
			installDir: installDir,
			goos:       "linux",
			want:       "",
		},
		{
			name:       "current dir token unchanged",
			input:      ".",
			installDir: installDir,
			goos:       "linux",
			want:       ".",
		},
		{
			name:       "parent dir token unchanged",
			input:      "..",
			installDir: installDir,
			goos:       "linux",
			want:       "..",
		},
		{
			name:       "empty install dir unchanged",
			input:      "updater",
			installDir: "",
			goos:       "linux",
			want:       "updater",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveExecPathForOS(tt.input, tt.installDir, tt.goos)
			if got != tt.want {
				t.Errorf("resolveExecPathForOS(%q, %q, %q) = %q, want %q", tt.input, tt.installDir, tt.goos, got, tt.want)
			}
		})
	}
}

func TestResolveExecPath_ExecutesWithoutErrDot(t *testing.T) {
	installDir := t.TempDir()
	untrustedDir := t.TempDir()

	bareName := "pc-edgenode-updater"
	otherName := "untrusted-only-updater"
	if runtime.GOOS == "windows" {
		bareName += ".exe"
		otherName += ".exe"
	}

	copySelf := func(dst string) {
		t.Helper()
		srcFile, err := os.Open(os.Args[0])
		if err != nil {
			t.Fatalf("open test binary: %v", err)
		}
		defer srcFile.Close()

		dstFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			t.Fatalf("create %s: %v", dst, err)
		}
		if _, err := io.Copy(dstFile, srcFile); err != nil {
			_ = dstFile.Close()
			t.Fatalf("copy %s: %v", dst, err)
		}
		if err := dstFile.Close(); err != nil {
			t.Fatalf("close %s: %v", dst, err)
		}
	}

	copySelf(filepath.Join(installDir, bareName))
	copySelf(filepath.Join(untrustedDir, otherName))

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(origWD)
	})

	// Prepend "." to PATH so Go's exec.LookPath hits ErrDot on bare relative executables.
	t.Setenv("PATH", "."+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := os.Chdir(installDir); err != nil {
		t.Fatalf("chdir installDir: %v", err)
	}
	if err := exec.Command(bareName, "-test.run=^$").Run(); !errors.Is(err, exec.ErrDot) {
		t.Fatalf("expected bare exec to fail with exec.ErrDot, got: %v", err)
	}

	resolved := resolveExecPath(bareName, installDir)
	if err := exec.Command(resolved, "-test.run=^$").Run(); err != nil {
		t.Fatalf("expected resolved exec %q to succeed, got: %v", resolved, err)
	}

	// Ensure a binary only present in the current working directory is never pinned and still triggers ErrDot.
	if err := os.Chdir(untrustedDir); err != nil {
		t.Fatalf("chdir untrustedDir: %v", err)
	}
	if got := resolveExecPath(otherName, installDir); got != otherName {
		t.Fatalf("resolveExecPath(%q, %q) = %q, want %q", otherName, installDir, got, otherName)
	}
	if err := exec.Command(resolveExecPath(otherName, installDir), "-test.run=^$").Run(); !errors.Is(err, exec.ErrDot) {
		t.Fatalf("expected untrusted CWD exec to fail with exec.ErrDot, got: %v", err)
	}
}
