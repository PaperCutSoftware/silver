// SILVER - Service Wrapper
//
// Copyright (c) 2014-2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.

//go:build !windows

package config

import (
	"fmt"
	"os/user"
	"path/filepath"
)

// homeDir looks up home from the uid, not $HOME: sudo can keep the invoking user's $HOME.
func homeDir() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(u.HomeDir) {
		return "", fmt.Errorf("current user's home directory %q is not an absolute path", u.HomeDir)
	}
	return u.HomeDir, nil
}
