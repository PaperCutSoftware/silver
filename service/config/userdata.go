// SILVER - Service Wrapper
//
// Copyright (c) 2014-2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.

package config

import "path/filepath"

// UserDataDir returns the current user's data directory for appName, used for ${UserData}:
//
//	Windows: %LOCALAPPDATA%\<appName> (fallback %APPDATA%)
//	macOS:   <home>/Library/Application Support/<appName>
//	Linux:   ${XDG_DATA_HOME:-<home>/.local/share}/<appName>
//
// userDataBaseDir is implemented per OS. Relative paths from the environment are ignored.
func UserDataDir(appName string) (string, error) {
	base, err := userDataBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appName), nil
}
