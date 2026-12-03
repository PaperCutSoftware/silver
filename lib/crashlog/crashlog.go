// SILVER - Service Wrapper
//
// Copyright (c) 2014-2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.

// Package crashlog records unhandled panics and fatal runtime crashes to a
// dedicated log file so background services do not disappear silently.
//
// Importing this package initializes standard descriptor guards on Unix to
// protect against runtime descriptor conflicts.
package crashlog

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

const (
	crashLogMaxSize    = 1 << 20
	crashLogMaxBackups = 2
	startHeaderPrefix  = "--- Silver started at "
	startHeaderSuffix  = " ---"
)

var goroutineHeaderRe = regexp.MustCompile(`^goroutine \d+ \[`)

// redirectStderr points the process's stderr at the crash log; mockable for tests.
var redirectStderr = redirectStderrImpl

// changeOwnerFunc sets the crash log's owner; mockable for tests.
var changeOwnerFunc = changeOwner

// setupFunc is the crash capture setup run by Start; mockable for tests.
var setupFunc = setup

// stdFdsMissing records whether any of fds 0-2 was closed at startup.
var stdFdsMissing = reserveStdFds()

// Options configures crash capture for the service.
type Options struct {
	// Crash log destination. An empty path disables crash logging.
	Path string
	// The OS account which should own the crash log file.
	Owner string
	// The version of Silver, written into the crash log session headers.
	Version string
	// If the service already writes it's logs to stderr, then we should
	// disable Crash logging, to avoid mixing the two.
	StderrInUse bool
}

// Enable crash logging and rotation for Silver
func Start(opts Options, logger *log.Logger) {
	if opts.Path == "" {
		return
	}
	if opts.StderrInUse {
		logger.Printf(`WARNING: CrashLogFile is ignored because LogFile is "os.stdout". The two settings can't be used together.`)
		return
	}

	if stdFdsMissing {
		logger.Printf("WARNING: CrashLogFile is ignored because standard input, output or error was closed when Silver started.")
		return
	}
	setupFunc(opts.Path, opts.Owner, opts.Version, logger)
}

// handle to prevent GC from collecting
var stderrFile *os.File

func setup(path, owner, version string, logger *log.Logger) {
	previousLog := path
	// rotate on start
	if rotated, err := rotateCrashLog(path, crashLogMaxSize, crashLogMaxBackups); err != nil {
		logger.Printf("WARNING: Unable to rotate crash log %s: %v", path, err)
	} else if rotated {
		previousLog = path + ".1"
	}
	reportEarlyTermination(previousLog, logger)
	enableCrashOutput(path, owner, version, logger)
}

// rotateCrashLog shifts path to path.1, path.1 to path.2 and so on, if
// maxSize is reached
func rotateCrashLog(path string, maxSize int64, maxBackups int) (rotated bool, err error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Size() < maxSize {
		return false, nil
	}

	for i := maxBackups; i > 0; i-- {
		from := path
		if i > 1 {
			from = fmt.Sprintf("%s.%d", path, i-1)
		}
		to := fmt.Sprintf("%s.%d", path, i)
		// Stop rotation on the first failure to prevent existing crash logs
		// from being overwritten.
		if err := os.Rename(from, to); err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	return true, nil
}

func enableCrashOutput(path, owner, version string, logger *log.Logger) {
	// Every goroutine will dump their stack and values, so make sure it's
	// unreadable by others by default
	f, err := openPlainFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		logger.Printf("WARNING: Unable to open crash log %s: %v", path, err)
		return
	}
	if f.Fd() == 2 {
		// if stderr was directly assigned, keep the reference to prevent GC
		stderrFile = f
	} else {
		defer f.Close()
	}
	if _, err := f.WriteString(startMarker(time.Now(), os.Getpid(), version)); err != nil {
		logger.Printf("WARNING: Unable to write start marker to crash log %s: %v", path, err)
	}
	if owner != "" {
		if err := changeOwnerFunc(f, owner); err != nil {
			logger.Printf("WARNING: Unable to set owner of crash log %s: %v", path, err)
		}
	}

	if err := redirectStderr(f); err != nil {
		logger.Printf("WARNING: Unable to enable crash output to %s: %v", path, err)
		return
	}
	debug.SetTraceback("all")
	logger.Printf("Crash output enabled: %s", path)
}

// openPlainFile opens path only if it is a regular file with no other names.
// Silver often runs as root or SYSTEM, so anyone able to write to the crash
// log's directory could otherwise use a link to make Silver append to, or hand
// ownership of, a file of their choosing.
func openPlainFile(path string, flag int, perm os.FileMode) (*os.File, error) {
	f, err := os.OpenFile(path, flag|safeOpenFlags, perm)
	if err != nil {
		if fi, lerr := os.Lstat(path); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%s is a symbolic link; the crash log must be a regular file", path)
		}
		return nil, err
	}
	fi, err := f.Stat()
	if err == nil {
		switch {
		// Windows can report directories as Size 0, so check the type explicitly.
		case !fi.Mode().IsRegular():
			err = fmt.Errorf("%s is not a regular file", path)
		case hardLinkCount(fi) > 1:
			err = fmt.Errorf("%s has other hard links; the crash log must be a regular file", path)
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func reportEarlyTermination(path string, logger *log.Logger) {
	crashed, crashTime, err := previousRunCrashed(path)
	if err != nil {
		logger.Printf("WARNING: Unable to read crash log %s: %v", path, err)
		return
	}
	if !crashed {
		return
	}
	logger.Printf("INFO: Silver terminated early during a previous run. See %s (last written %s).", path, crashTime.Format(time.RFC3339))
}

// previousRunCrashed reports whether a crash occurred since the last start
func previousRunCrashed(path string) (crashed bool, crashTime time.Time, err error) {
	f, err := openPlainFile(path, os.O_RDONLY, 0)
	if errors.Is(err, os.ErrNotExist) {
		return false, time.Time{}, nil
	}
	if err != nil {
		return false, time.Time{}, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return false, time.Time{}, err
	}
	size := info.Size()
	if size == 0 {
		return false, time.Time{}, nil
	}

	var window int64 = crashLogMaxSize
	if size < window {
		window = size
	}
	offset := size - window
	buf := make([]byte, window)
	n, err := f.ReadAt(buf, offset)
	if err != nil && err != io.EOF {
		return false, time.Time{}, err
	}

	lines := strings.Split(string(buf[:n]), "\n")
	if offset > 0 {
		// Discard the leading fragment from a mid-file read so crash pattern
		// matching evaluates only complete log lines.
		lines = lines[1:]
	}
	if !crashAfterLastStartHeader(lines) {
		return false, time.Time{}, nil
	}
	return true, info.ModTime(), nil
}

func crashAfterLastStartHeader(lines []string) bool {
	crashed := false
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		switch {
		case isStartHeader(line):
			crashed = false
		case isCrashLine(line):
			crashed = true
		}
	}
	return crashed
}

func isStartHeader(line string) bool {
	return strings.HasPrefix(line, startHeaderPrefix) && strings.HasSuffix(line, startHeaderSuffix)
}

func isCrashLine(line string) bool {
	return strings.HasPrefix(line, "panic: ") ||
		strings.HasPrefix(line, "fatal error: ") ||
		goroutineHeaderRe.MatchString(line)
}

func startMarker(now time.Time, pid int, version string) string {
	return "\n" + startHeaderPrefix + now.Format(time.RFC3339) + " (pid " + strconv.Itoa(pid) + ", version " + version + ")" + startHeaderSuffix + "\n"
}
