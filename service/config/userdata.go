// SILVER - Service Wrapper
//
// Copyright (c) 2014-2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.

package config

import "path/filepath"

// UserDataRoot returns the base directory for the current user's app data:
//
//	Windows: %LOCALAPPDATA% (fallback %APPDATA%)
//	macOS:   <home>/Library/Application Support
//	Linux:   $XDG_DATA_HOME (fallback <home>/.local/share)
//
// The directory is shared by all of the user's apps, so consumers should specify
// their own subdirectories.
func UserDataRoot() (string, error) {
	dir, err := userDataBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Clean(dir), nil
}
