// SILVER - Service Wrapper
//
// Copyright (c) 2014-2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.
package main

import (
	"os"
	"time"
)

// reloadSignal watches for service restart signals via a reload file.
// In active mode (standalone services), the service consumes (deletes) the file.
// In passive mode (such as AllUsers installations where multiple user sessions
// share one installation), instances watch the file without deleting it,
// restarting when the file is updated or touched.
type reloadSignal struct {
	path        string
	passive     bool
	baseline    fileState
	hasBaseline bool  // True once an initial filesystem check succeeds; avoids false restarts if startup checks encounter transient locks.
	startedAt   int64 // Timestamp (UnixNano) when the watcher started, used to ignore pre-existing reload files if the baseline check was delayed.
}

// fileState is comparable with ==, so mtime is stored as UnixNano rather than time.Time.
type fileState struct {
	exists bool
	mtime  int64 // zero when absent
}

// statFile returns the file's state. ok is false when it can't be determined.
func statFile(path string) (s fileState, ok bool) {
	info, err := os.Stat(path)
	switch {
	case err == nil:
		return fileState{exists: true, mtime: info.ModTime().UnixNano()}, true
	case os.IsNotExist(err):
		return fileState{}, true
	default:
		return fileState{}, false
	}
}

// newReloadSignal creates a watcher for service restart requests at path.
// In passive mode, it records the initial state of the reload file so existing
// update markers do not cause unwanted restarts when services or user sessions
// start up.
func newReloadSignal(path string, passive bool) *reloadSignal {
	r := &reloadSignal{path: path, passive: passive, startedAt: time.Now().UnixNano()}
	if passive {
		r.baseline, r.hasBaseline = statFile(path)
	}
	return r
}

// Poll reports whether a reload was requested.
func (r *reloadSignal) Poll() bool {
	if r.passive {
		return r.pollPassive()
	}
	return r.pollActive()
}

// pollActive consumes the reload file; it fires only if the removal succeeds.
func (r *reloadSignal) pollActive() bool {
	if _, err := os.Stat(r.path); err != nil {
		return false
	}
	return os.Remove(r.path) == nil
}

// pollPassive checks if the reload file was modified to signal an update restart.
func (r *reloadSignal) pollPassive() bool {
	current, ok := statFile(r.path)
	if !ok {
		return false // Transient error (e.g. file lock or scan): preserve baseline and retry next cycle.
	}
	if !r.hasBaseline {
		// The startup check was delayed by a transient error. Establish the baseline
		// now and only signal a reload if an update occurred after this process started,
		// preventing spurious restarts from leftover update markers.
		r.baseline, r.hasBaseline = current, true
		return current.exists && current.mtime > r.startedAt
	}
	previous := r.baseline
	r.baseline = current
	return current.exists && current != previous
}
