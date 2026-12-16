// SILVER - Service Wrapper
//
// Copyright (c) 2014-2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.

package config

import (
	"fmt"
	"path/filepath"
	"strings"
)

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

// UserDataResolver returns a ${UserData} resolver for the current user,
// defaulting to serviceName when UserDataSubdir is empty.
func UserDataResolver(serviceName string) func(subdir string) (string, error) {
	return func(subdir string) (string, error) {
		name, err := ResolveUserDataSubdir(subdir, serviceName)
		if err != nil {
			return "", err
		}
		return UserDataDir(name)
	}
}

// ResolveUserDataSubdir validates and expands UserDataSubdir (defaulting to serviceName if empty).
// Only ${ServiceName} is allowed as a variable, and the result must be a relative "/"-separated
// path inside the user's data directory.
func ResolveUserDataSubdir(subdir, serviceName string) (string, error) {
	if subdir == "" {
		return serviceName, nil
	}
	name := strings.ReplaceAll(subdir, "${ServiceName}", serviceName)
	switch {
	case strings.Contains(name, "${"):
		return "", fmt.Errorf("ServiceConfig.UserDataSubdir %q only supports the ${ServiceName} variable", subdir)
	case strings.ContainsAny(name, `\:`):
		return "", fmt.Errorf("ServiceConfig.UserDataSubdir %q cannot contain \\ or : (use / instead)", subdir)
	case !filepath.IsLocal(name) || filepath.Clean(name) == ".":
		return "", fmt.Errorf("ServiceConfig.UserDataSubdir %q must be a relative path inside the user data directory", subdir)
	}
	return name, nil
}
