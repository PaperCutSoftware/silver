// SILVER - Service Wrapper
//
// Copyright (c) 2014-2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.

// Package reloadfile owns the .reload file protocol.
package reloadfile

import (
	"fmt"
	"io/ioutil"
	"os"
	"time"
)

type Mode int

const (
	// Consume coordinates reloads for standard single-instance services.
	// The running instance exclusively claims and clears the reload signal
	Consume Mode = iota

	// Observe coordinates reloads across multi-user or shared installations
	// (such as per-user session agents in an AllUsers deployment).
	Observe
)

func (m Mode) String() string {
	switch m {
	case Consume:
		return "consume"
	case Observe:
		return "observe"
	default:
		return fmt.Sprintf("Mode(%d)", int(m))
	}
}

// Request a reload.
func Request(path string, perm os.FileMode) error {
	if err := ioutil.WriteFile(path, []byte{}, perm); err != nil {
		return err
	}
	now := time.Now()
	// explicitly set a new mtime, rather than rely on OS behaviour.
	return os.Chtimes(path, now, now)
}

// Pending reports whether the reload file exists.
func Pending(path string) bool {
	_, err := os.Stat(path)
	return !os.IsNotExist(err)
}
