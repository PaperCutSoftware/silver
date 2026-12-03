package crashlog

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// crashTempDir returns a temporary directory removed on a best-effort basis.
// setup may keep the crash log open, which would make t.TempDir's
// cleanup fail on Windows.
func crashTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "silver-crashlog-test-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

type redirectCall struct {
	called bool
	name   string
	file   *os.File
}

// stubRedirect replaces setCrashOutputFunc for the duration of the test.
func stubRedirect(t *testing.T, ret error) *redirectCall {
	t.Helper()
	rc := &redirectCall{}
	old := setCrashOutputFunc
	setCrashOutputFunc = func(f *os.File) error {
		rc.called = true
		rc.file = f
		if f != nil {
			rc.name = f.Name()
		}
		return ret
	}
	t.Cleanup(func() { setCrashOutputFunc = old })
	return rc
}

type ownerCall struct {
	called bool
	name   string
	owner  string
}

func stubOwner(t *testing.T, ret error) *ownerCall {
	t.Helper()
	oc := &ownerCall{}
	old := changeOwnerFunc
	changeOwnerFunc = func(f *os.File, owner string) error {
		oc.called = true
		oc.name = f.Name()
		oc.owner = owner
		return ret
	}
	t.Cleanup(func() { changeOwnerFunc = old })
	return oc
}

const absent = "\x00absent"

// blockRotation makes renaming path.1 onto path.2 fail by placing a non-empty
// directory at path.2, alongside an existing path.1.
func blockRotation(t *testing.T, path, backup1 string) {
	t.Helper()
	if err := os.WriteFile(path+".1", []byte(backup1), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(path+".2", "sub"), 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(path+".2", "sub", "f"), []byte("x"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func checkCrashFiles(t *testing.T, path string, want map[string]string) {
	t.Helper()
	for suffix, w := range want {
		got, err := os.ReadFile(path + suffix)
		if w == absent {
			if err == nil || !os.IsNotExist(err) {
				t.Errorf("expected %s not to exist, got err %v", path+suffix, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("ReadFile %s: %v", path+suffix, err)
			continue
		}
		if string(got) != w {
			t.Errorf("%s: got %d bytes %.40q, want %d bytes %.40q", path+suffix, len(got), got, len(w), w)
		}
	}
}

// a fixed modification time given to crash log fixtures.
var crashMTime = time.Date(2024, time.March, 4, 5, 6, 7, 0, time.Local)

func setCrashMTime(t *testing.T, name string) {
	t.Helper()
	if err := os.Chtimes(name, crashMTime, crashMTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
}

// skipIfPermsIgnored skips tests that rely on file permission bits.
func skipIfPermsIgnored(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permission bits are not enforced here")
	}
}

// skipOnWindows skips tests of protections that exist only on Unix.
func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("not protected against on Windows")
	}
}

// mkfifo creates a named pipe; nil where unsupported. Set by a Unix test file.
var mkfifo func(path string) error

// linkTarget is the content of a file that a link at the crash log path points to.
const linkTarget = "not the crash log\n"

// writeLinkTarget writes linkTarget to the file "target" beside path, and returns its path.
func writeLinkTarget(t *testing.T, path string) string {
	t.Helper()
	target := filepath.Join(filepath.Dir(path), "target")
	if err := os.WriteFile(target, []byte(linkTarget), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return target
}

// testVersion is the build version passed to setup by these tests.
const testVersion = "1.2.3-test"

var startHeaderRe = regexp.MustCompile(`^\n--- Silver started at ([^\n]+) \(pid (\d+), version ([^\n]*)\) ---\n$`)

// checkHeaderAppended checks got is prefix followed by exactly one start header
// whose time lies within [after, before], with the given pid and version.
// A pid of 0 accepts any pid.
func checkHeaderAppended(t *testing.T, name, got, prefix string, after, before time.Time, pid int, version string) {
	t.Helper()
	if !strings.HasPrefix(got, prefix) {
		t.Errorf("%s: expected previous content (%d bytes) kept, got %d bytes %.60q", name, len(prefix), len(got), got)
		return
	}
	rest := got[len(prefix):]
	m := startHeaderRe.FindStringSubmatch(rest)
	if m == nil {
		t.Errorf("%s: expected exactly one start header appended, got %q", name, rest)
		return
	}
	ts, err := time.Parse(time.RFC3339, m[1])
	if err != nil {
		t.Errorf("%s: header time %q is not RFC3339: %v", name, m[1], err)
		return
	}
	if ts.Before(after.Truncate(time.Second)) || ts.After(before) {
		t.Errorf("%s: header time %v not within [%v, %v]", name, ts, after, before)
	}
	if pid != 0 && m[2] != strconv.Itoa(pid) {
		t.Errorf("%s: header pid %s, want %d", name, m[2], pid)
	}
	if m[3] != version {
		t.Errorf("%s: header version %q, want %q", name, m[3], version)
	}
}

func TestSetup(t *testing.T) {
	const cleanHeader = "\n--- Silver started at 2024-01-02T03:04:05Z (pid 1, version 1.2.3) ---\n"
	full := strings.Repeat("x", crashLogRotateSize-len(cleanHeader)) + cleanHeader
	crash := "panic: boom\n\ngoroutine 1 [running]:\nmain.main()\n"
	fullCrash := "panic: boom\n" + strings.Repeat("x", crashLogRotateSize-len("panic: boom\n")-1) + "\n"
	setMTime := func(t *testing.T, path string) { setCrashMTime(t, path) }
	const enabled = "Crash output enabled: <path>"
	tests := []struct {
		name         string
		owner        string
		existing     string // content written before setup; "" means no file
		setup        func(t *testing.T, path string)
		wantFiles    map[string]string // suffix -> content; for "" the content before the start header. nil means {"": existing}
		missingDir   bool
		refused      bool // the crash log is not opened, and any "target" file beside it is left unchanged
		ownerErr     error
		redirectErr  error
		defaultStub  bool // rely on TestMain's stub instead of stubbing here
		wantRedirect bool
		wantOwner    bool
		wantLog      []string // in order; "<path>" is replaced with the crash log path, "<mtime>" with crashMTime in RFC3339
		notLog       []string
	}{
		{
			name:         "new file",
			wantRedirect: true,
			wantLog:      []string{enabled},
			notLog:       []string{"WARNING", "INFO"},
		},
		{
			name:         "existing file appended",
			existing:     "previous crash output\n",
			wantRedirect: true,
			wantLog:      []string{enabled},
		},
		{
			name:         "sets owner",
			owner:        "svc_user",
			wantRedirect: true,
			wantOwner:    true,
			wantLog:      []string{enabled},
		},
		{
			name:         "owner change fails",
			owner:        "svc_user",
			ownerErr:     errors.New("no such user"),
			wantRedirect: true,
			wantOwner:    true,
			wantLog:      []string{"WARNING: Unable to set owner of crash log <path>: ", enabled},
		},
		{
			name:       "missing directory",
			missingDir: true,
			wantLog:    []string{"WARNING: Unable to open crash log <path>: "},
			notLog:     []string{"Crash output enabled"},
		},
		{
			name:         "redirect fails",
			redirectErr:  errors.New("dup failed"),
			wantRedirect: true,
			wantLog:      []string{"WARNING: Unable to enable crash output to <path>: "},
			notLog:       []string{"Crash output enabled"},
		},
		{
			name:        "TestMain stub refuses redirect",
			defaultStub: true,
			wantLog:     []string{"WARNING: Unable to enable crash output to <path>: ", errRedirectNotStubbed.Error()},
			notLog:      []string{"Crash output enabled"},
		},
		{
			name:         "full log rotated",
			existing:     full,
			wantFiles:    map[string]string{"": "", ".1": full, ".2": absent},
			wantRedirect: true,
			wantLog:      []string{enabled},
			notLog:       []string{"WARNING", "INFO"},
		},
		{
			name:         "log below limit not rotated",
			existing:     full[1:],
			wantFiles:    map[string]string{"": full[1:], ".1": absent},
			wantRedirect: true,
			wantLog:      []string{enabled},
			notLog:       []string{"WARNING", "INFO"},
		},
		{
			name:         "rotation fails",
			existing:     full,
			setup:        func(t *testing.T, path string) { blockRotation(t, path, "backup-one") },
			wantFiles:    map[string]string{"": full, ".1": "backup-one"},
			wantRedirect: true,
			wantLog:      []string{"WARNING: Unable to rotate crash log <path>: ", enabled},
		},
		{
			name:         "previous crash",
			existing:     crash,
			setup:        setMTime,
			wantRedirect: true,
			wantLog:      []string{"INFO: Silver terminated early during a previous run. See <path> (last written <mtime>).", enabled},
			notLog:       []string{"WARNING"},
		},
		{
			name:         "start header after crash",
			existing:     crash + "\n--- Silver started at 2024-01-02T03:04:05Z (pid 42) ---\n",
			wantRedirect: true,
			wantLog:      []string{enabled},
			notLog:       []string{"WARNING", "INFO", "terminated early"},
		},
		{
			name:         "previous crash in full log",
			existing:     fullCrash,
			setup:        setMTime,
			wantFiles:    map[string]string{"": "", ".1": fullCrash, ".2": absent},
			wantRedirect: true,
			wantLog:      []string{"INFO: Silver terminated early during a previous run. See <path>.1 (last written <mtime>).", enabled},
			notLog:       []string{"See <path> (", "WARNING"},
		},
		{
			name:     "crash log unreadable",
			existing: crash,
			setup: func(t *testing.T, path string) {
				skipIfPermsIgnored(t)
				if err := os.Chmod(path, 0200); err != nil {
					t.Fatalf("Chmod: %v", err)
				}
			},
			wantRedirect: true,
			wantLog:      []string{"WARNING: Unable to read crash log <path>: ", enabled},
			notLog:       []string{"terminated early"},
		},
		{
			name:  "symbolic link refused",
			owner: "svc_user",
			setup: func(t *testing.T, path string) {
				skipOnWindows(t)
				if err := os.Symlink(writeLinkTarget(t, path), path); err != nil {
					t.Fatalf("Symlink: %v", err)
				}
			},
			refused: true,
			wantLog: []string{
				"WARNING: Unable to read crash log <path>: <path> is a symbolic link",
				"WARNING: Unable to open crash log <path>: <path> is a symbolic link",
			},
			notLog: []string{"Crash output enabled"},
		},
		{
			name:  "hard link refused",
			owner: "svc_user",
			setup: func(t *testing.T, path string) {
				skipOnWindows(t)
				if err := os.Link(writeLinkTarget(t, path), path); err != nil {
					t.Fatalf("Link: %v", err)
				}
			},
			refused: true,
			wantLog: []string{
				"WARNING: Unable to read crash log <path>: <path> has other hard links",
				"WARNING: Unable to open crash log <path>: <path> has other hard links",
			},
			notLog: []string{"Crash output enabled"},
		},
		{
			name: "named pipe refused without hanging",
			setup: func(t *testing.T, path string) {
				if mkfifo == nil {
					t.Skip("named pipes are not supported here")
				}
				if err := mkfifo(path); err != nil {
					t.Fatalf("mkfifo: %v", err)
				}
			},
			refused: true,
			wantLog: []string{
				"WARNING: Unable to read crash log <path>: <path> is not a regular file",
				"WARNING: Unable to open crash log <path>: ",
			},
			notLog: []string{"Crash output enabled"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var rc *redirectCall
			if !tc.defaultStub {
				rc = stubRedirect(t, tc.redirectErr)
			}
			oc := stubOwner(t, tc.ownerErr)
			dir := crashTempDir(t)
			if tc.missingDir {
				dir = filepath.Join(dir, "does-not-exist")
			}
			path := filepath.Join(dir, "crash.log")
			if tc.existing != "" {
				if err := os.WriteFile(path, []byte(tc.existing), 0644); err != nil {
					t.Fatalf("WriteFile: %v", err)
				}
			}
			if tc.setup != nil {
				tc.setup(t, path)
			}

			var buf bytes.Buffer
			start := time.Now()
			setup(path, tc.owner, testVersion, log.New(&buf, "", 0))
			end := time.Now()
			out := buf.String()

			expand := strings.NewReplacer("<path>", path, "<mtime>", crashMTime.Format(time.RFC3339))
			pos := 0
			for _, w := range tc.wantLog {
				w = expand.Replace(w)
				i := strings.Index(out[pos:], w)
				if i < 0 {
					t.Errorf("expected %q in log in order, got %q", w, out)
					continue
				}
				pos += i + len(w)
			}
			for _, n := range append(tc.notLog, "Unable to write start marker") {
				if n = expand.Replace(n); strings.Contains(out, n) {
					t.Errorf("expected no %q in log, got %q", n, out)
				}
			}

			if rc != nil {
				if rc.called != tc.wantRedirect {
					t.Errorf("setCrashOutputFunc called = %v, want %v", rc.called, tc.wantRedirect)
				}
				if rc.called && (rc.file == nil || filepath.Clean(rc.name) != filepath.Clean(path)) {
					t.Errorf("expected setCrashOutputFunc to receive open file %q, got %q", path, rc.name)
				}
			}

			if oc.called != tc.wantOwner {
				t.Errorf("owner change called = %v, want %v", oc.called, tc.wantOwner)
			}
			if oc.called && (filepath.Clean(oc.name) != filepath.Clean(path) || oc.owner != tc.owner) {
				t.Errorf("expected owner change (%q, %q), got (%q, %q)", path, tc.owner, oc.name, oc.owner)
			}

			if tc.refused {
				target := filepath.Join(dir, "target")
				if got, err := os.ReadFile(target); err == nil && string(got) != linkTarget {
					t.Errorf("expected %s unchanged, got %q", target, got)
				}
				return
			}
			if tc.missingDir {
				if _, err := os.Stat(path); err == nil {
					t.Errorf("expected crash log %s not to exist", path)
				}
				return
			}
			if tc.existing == "" && runtime.GOOS != "windows" {
				fi, err := os.Stat(path)
				if err != nil {
					t.Fatalf("Stat: %v", err)
				}
				if perm := fi.Mode().Perm(); perm != 0o600 {
					t.Errorf("expected crash log mode 0600, got %#o", perm)
				}
			}
			os.Chmod(path, 0644) // make an unreadable fixture readable for the checks below

			wantFiles := map[string]string{"": tc.existing}
			if tc.wantFiles != nil {
				wantFiles = map[string]string{}
				for k, v := range tc.wantFiles {
					wantFiles[k] = v
				}
			}
			prefix := wantFiles[""]
			delete(wantFiles, "")
			if got, err := os.ReadFile(path); err != nil {
				t.Errorf("ReadFile %s: %v", path, err)
			} else {
				checkHeaderAppended(t, path, string(got), prefix, start, end, os.Getpid(), testVersion)
			}
			checkCrashFiles(t, path, wantFiles)
		})
	}
}

func TestPreviousRunCrashed(t *testing.T) {
	fixed := time.Date(2024, time.January, 2, 3, 4, 5, 0, time.UTC)
	if got, want := startMarker(fixed, 1234, "1.2.3"), "\n--- Silver started at 2024-01-02T03:04:05Z (pid 1234, version 1.2.3) ---\n"; got != want {
		t.Errorf("startMarker = %q, want %q", got, want)
	}
	marker := startMarker(fixed, 1234, "1.2.3")
	const header = "--- Silver started at 2024-01-02T03:04:05Z (pid 1) ---"
	// Longest realistic header: widest timestamp offset, pid and version.
	longest := startMarker(time.Date(2024, time.January, 2, 3, 4, 5, 0, time.FixedZone("", -12*3600)), 2147483647, "10.20.300-rc.12+build.4567")
	if len(longest) > crashLookbackBytes/2 {
		t.Errorf("start header is %d bytes, too close to crashLookback (%d)", len(longest), crashLookbackBytes)
	}
	big := strings.Repeat("x", 4*crashLookbackBytes) + "\n"

	tests := []struct {
		name    string
		content string
		noFile  bool
		dir     bool // a directory at path: a read error other than not-exist
		want    bool
		wantErr bool
	}{
		{name: "missing file", noFile: true},
		{name: "empty file", content: ""},
		{name: "only newlines", content: "\n\r\n\n"},
		{name: "header only", content: marker},
		{name: "longest header only", content: longest},
		{name: "header without trailing newline", content: "panic: boom\n" + header},
		{name: "CRLF header", content: "panic: boom\r\n" + header + "\r\n\r\n"},
		{name: "crash followed by header", content: "panic: boom\n\ngoroutine 1 [running]:\n" + marker},
		{name: "header with unvalidated contents", content: "panic: boom\n--- Silver started at not-a-time ---\n"},
		{name: "header at end of file larger than lookback", content: big + marker},
		{name: "header after several crashes", content: marker + "panic: a\n" + marker + "panic: b\n" + marker},
		{name: "crash with no header", content: "panic: boom\n\ngoroutine 1 [running]:\nmain.main()\n", want: true},
		{name: "header followed by crash", content: marker + "panic: boom\n", want: true},
		{name: "crash without trailing newline", content: marker + "panic: boom", want: true},
		{name: "header followed by other output", content: marker + "gc 1 @0.001s 2%: ...\n", want: true},
		{name: "crash longer than lookback", content: marker + "panic: boom\n" + big, want: true},
		{name: "indented header does not count", content: "panic: boom\n " + header + "\n", want: true},
		{name: "old restart marker does not count", content: "panic: boom\n--- Silver restarted at 2024-01-02T03:04:05Z ---\n", want: true},
		{name: "read error", dir: true, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "crash.log")
			switch {
			case tc.dir:
				if err := os.Mkdir(path, 0755); err != nil {
					t.Fatalf("Mkdir: %v", err)
				}
			case !tc.noFile:
				if err := os.WriteFile(path, []byte(tc.content), 0644); err != nil {
					t.Fatalf("WriteFile: %v", err)
				}
				setCrashMTime(t, path)
			}

			crashed, crashTime, err := previousRunCrashed(path)

			if tc.wantErr {
				if err == nil || os.IsNotExist(err) {
					t.Errorf("expected a read error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if crashed != tc.want {
				t.Errorf("crashed = %v, want %v", crashed, tc.want)
			}
			if crashed && !crashTime.Equal(crashMTime) {
				t.Errorf("crashTime = %v, want file mod time %v", crashTime, crashMTime)
			}
			if (tc.noFile || tc.content == "") && !crashTime.IsZero() {
				t.Errorf("crashTime = %v, want zero", crashTime)
			}
			if !tc.noFile {
				checkCrashFiles(t, path, map[string]string{"": tc.content})
			}
		})
	}
}

func TestRotateCrashLog(t *testing.T) {
	if crashLogRotateSize != 10<<20 || crashLogMaxBackups != 2 {
		t.Errorf("crashLogRotateSize = %d, crashLogMaxBackups = %d; want %d, 2", crashLogRotateSize, crashLogMaxBackups, 10<<20)
	}

	const maxSize = 10
	tests := []struct {
		name        string
		files       map[string]string // suffix -> content written before rotation
		block       bool              // blockRotation with path.1 = "backup-one"
		wantRotated bool
		wantErr     bool
		want        map[string]string
	}{
		{
			name: "missing file",
			want: map[string]string{"": absent, ".1": absent, ".2": absent},
		},
		{
			name:  "empty file",
			files: map[string]string{"": ""},
			want:  map[string]string{"": "", ".1": absent},
		},
		{
			name:  "smaller than limit",
			files: map[string]string{"": "123456789", ".1": "backup-one"},
			want:  map[string]string{"": "123456789", ".1": "backup-one", ".2": absent},
		},
		{
			name:        "exactly at limit",
			files:       map[string]string{"": "0123456789"},
			wantRotated: true,
			want:        map[string]string{"": absent, ".1": "0123456789", ".2": absent},
		},
		{
			name:        "above limit",
			files:       map[string]string{"": "current-log-full"},
			wantRotated: true,
			want:        map[string]string{"": absent, ".1": "current-log-full", ".2": absent},
		},
		{
			name:        "backups shift and oldest dropped",
			files:       map[string]string{"": "current-log-full", ".1": "backup-one", ".2": "backup-two"},
			wantRotated: true,
			want:        map[string]string{"": absent, ".1": "current-log-full", ".2": "backup-one", ".3": absent},
		},
		{
			name:        "existing .1 shifts to missing .2",
			files:       map[string]string{"": "current-log-full", ".1": "backup-one"},
			wantRotated: true,
			want:        map[string]string{"": absent, ".1": "current-log-full", ".2": "backup-one"},
		},
		{
			name:        "missing .1 skipped",
			files:       map[string]string{"": "current-log-full", ".2": "backup-two"},
			wantRotated: true,
			want:        map[string]string{"": absent, ".1": "current-log-full", ".2": "backup-two"},
		},
		{
			name:    "rename fails stops rotation",
			files:   map[string]string{"": "current-log-full"},
			block:   true,
			wantErr: true,
			want:    map[string]string{"": "current-log-full", ".1": "backup-one"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "crash.log")
			for suffix, content := range tc.files {
				if err := os.WriteFile(path+suffix, []byte(content), 0644); err != nil {
					t.Fatalf("WriteFile: %v", err)
				}
			}
			if tc.block {
				blockRotation(t, path, "backup-one")
			}

			rotated, err := rotateCrashLog(path, maxSize, crashLogMaxBackups)

			if tc.wantErr {
				var linkErr *os.LinkError
				if !errors.As(err, &linkErr) || os.IsNotExist(err) {
					t.Errorf("expected rename error, got %v", err)
				}
				if fi, statErr := os.Stat(path + ".2"); statErr != nil || !fi.IsDir() {
					t.Errorf("expected %s.2 directory left in place, got %v", path, statErr)
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if rotated != tc.wantRotated {
					t.Errorf("rotated = %v, want %v", rotated, tc.wantRotated)
				}
			}
			checkCrashFiles(t, path, tc.want)
		})
	}
}
