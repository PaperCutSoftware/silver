// SILVER - Service Wrapper
//
// Copyright (c) 2014-2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.
package main

import (
	"os"
	"time"

	"github.com/papercutsoftware/silver/service/config"
)

// reloadSignal monitors for incoming restart or update requests directed at the running service instance.
type reloadSignal interface {
	// Poll reports whether an application reload or restart has been requested since the last check.
	Poll() bool
}

// newReloadSignal constructs a reload monitor configured for the specified coordination mode (see config.ReloadMode).
func newReloadSignal(path string, mode config.ReloadMode) reloadSignal {
	if mode == config.ReloadObserve {
		return newObservingReloadSignal(path)
	}
	return &consumingReloadSignal{path: path}
}

// consumingReloadSignal implements exclusive reload signaling for single-instance services.
type consumingReloadSignal struct {
	path string
}

// Poll detects pending reload requests and acknowledges them immediately so each request is handled exactly once.
func (r *consumingReloadSignal) Poll() bool {
	if _, err := os.Stat(r.path); err != nil {
		return false
	}
	return os.Remove(r.path) == nil
}

// observingReloadSignal monitors shared reload requests non-destructively,
// allowing concurrent service instances across user sessions to independently detect update events.
type observingReloadSignal struct {
	path        string
	baseline    fileState // Snapshot of the signal state from the previous check; changes represent a new reload request.
	hasBaseline bool      // hasBaseline tracks whether the initial state has been established, preventing false restarts during startup contention.
	startedAt   int64     // Startup timestamp used to ignore stale reload signals left over from previous installations.
}

// newObservingReloadSignal initializes an observing reload monitor, establishing an initial baseline
// to ensure stale signals from prior updates do not trigger an immediate, unintended restart at startup.
func newObservingReloadSignal(path string) *observingReloadSignal {
	r := &observingReloadSignal{path: path, startedAt: time.Now().UnixNano()}
	r.baseline, r.hasBaseline = statFile(path)
	return r
}

// Poll signals when the file is present and differs from the last state seen.
func (r *observingReloadSignal) Poll() bool {
	current, ok := statFile(r.path)
	if !ok {
		return false // Transient error (e.g. file lock or scan): keep the baseline and retry next cycle.
	}
	if !r.hasBaseline {
		// We don't have an initial state to compare against yet.
		// If the last modified time of the signal is after the watcher has
		// started, then we can consider it to be a valid reload signal.
		r.baseline, r.hasBaseline = current, true
		return current.exists && current.mtime > r.startedAt
	}
	previous := r.baseline
	r.baseline = current
	return current.exists && current != previous
}

// fileState captures a point-in-time snapshot of the reload signal's existence and modification timestamp.
type fileState struct {
	exists bool
	mtime  int64 // Timestamp in nanoseconds (zero when absent); comparable via equality operators.
}

// statFile snapshots the signal state, returning ok=false if the target is temporarily inaccessible.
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
