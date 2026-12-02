package reloadfile

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRequest_CreatesOrRefreshesFile(t *testing.T) {
	cases := []struct {
		name     string
		existing bool // a .reload left over from an earlier update
	}{
		{name: "absent"},
		{name: "left over from an earlier update", existing: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, path := reloadPath(t)
			if tc.existing {
				writeReloadFile(t, path, time.Now().Add(-time.Hour))
			}
			before := time.Now().Add(-time.Minute)

			if err := Request(path, 0644); err != nil {
				t.Fatalf("Request() = %v", err)
			}
			if !Pending(path) {
				t.Fatal("Pending() = false right after Request(), want true")
			}
			got := mtimeOf(t, path)
			if got.Before(before) {
				t.Fatalf("mtime after Request() = %v, want about now", got)
			}
		})
	}
}

func TestRequest_ErrorWhenDirectoryMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", ".reload")
	if err := Request(path, 0644); err == nil {
		t.Fatal("Request() = nil, want an error")
	}
}

// Pending is existence only, a reload request does not expire.
func TestPending(t *testing.T) {
	cases := []struct {
		name   string
		noFile bool
		age    time.Duration // mtime is now minus age; negative is in the future
		want   bool
	}{
		{name: "no file", noFile: true, want: false},
		{name: "just written", age: 0, want: true},
		{name: "left over from an earlier update", age: time.Hour, want: true},
		{name: "far future mtime (clock skew)", age: -time.Hour, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, path := reloadPath(t)
			if !tc.noFile {
				writeReloadFile(t, path, time.Now().Add(-tc.age))
			}
			if got := Pending(path); got != tc.want {
				t.Errorf("Pending() = %v, want %v", got, tc.want)
			}
		})
	}
}

func mtimeOf(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.ModTime()
}
