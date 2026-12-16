// SILVER - Service Wrapper
//
// Copyright (c) 2014-2021 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.
//
// FUTURE: Parsing structs should be separated from returns structs.  The
//         return structs should have types like time.Duration, etc.
//

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"strings"

	"github.com/papercutsoftware/silver/lib/osutils"
	"github.com/papercutsoftware/silver/lib/pathutils"
)

const stopFileName = ".stop"
const ReloadFileName = ".reload"
const userDataVar = "${UserData}"

// UserDataVar is the ${UserData} token, for callers that keep it unresolved.
const UserDataVar = userDataVar

type Config struct {
	ServiceDescription ServiceDescription
	ServiceConfig      ServiceConfig
	Include            []string
	// Kept raw from the main conf so includes resolve ${UserData} the same way.
	userDataSubdir  string
	EnvironmentVars map[string]string
	Services        []Service
	StartupTasks    []StartupTask
	ScheduledTasks  []ScheduledTask
	Commands        []Command
}

type ServiceDescription struct {
	Name        string
	DisplayName string
	Description string
}

type ServiceConfig struct {
	StopFile               string
	ReloadFile             string
	LogFile                string
	LogFileMaxSizeMb       int64
	LogFileMaxBackupFiles  int
	PidFile                string
	UserLevel              bool   // Deprecated: use ServiceLevel "user"
	ServiceLevel           string // "system" (default), "allusers" or "user"
	UserName               string
	LogFileTimestampFormat string
	CrashLogFile           string
	// UserDataSubdir sets the folder under the user's data directory for ${UserData}
	// (e.g. "MyCompany/My App"). Defaults to the service name when empty.
	// Only validated when ${UserData} is resolved.
	UserDataSubdir string
}

type command struct {
	Path string
	Args []string
}

type Service struct {
	command
	GracefulShutdownTimeoutSecs int
	MaxCrashCountPerHour        int
	RestartDelaySecs            int
	StartupDelaySecs            int
	MonitorPing                 *MonitorPing
}

type MonitorPing struct {
	URL                   string
	IntervalSecs          int
	TimeoutSecs           int
	StartupDelaySecs      int
	RestartOnFailureCount int
}

type Task struct {
	command
	TimeoutSecs            int
	StartupDelaySecs       int
	StartupRandomDelaySecs int
}

type StartupTask struct {
	Task
	Async bool
}

type ScheduledTask struct {
	Task
	Schedule string
}

type Command struct {
	command
	Name        string
	TimeoutSecs int
}

type ReplacementVars struct {
	ServiceName string
	ServiceRoot string
	// UserData resolves ${UserData} when a conf uses it (nil means unavailable).
	// subdir is the raw UserDataSubdir from the main conf (empty if unset), including for merged includes.
	UserData func(subdir string) (string, error)
}

// LoadConfig parses config.
func LoadConfig(path string, vars ReplacementVars) (conf *Config, err error) {
	if !osutils.FileExists(path) {
		return nil, fmt.Errorf("The conf file does not exist. Please put the configuration file here: %s", path)
	}
	conf, err = load(path, vars, nil)
	if err != nil {
		return nil, err
	}
	err = conf.validate()
	if err != nil {
		return nil, err
	}
	return conf, nil
}

// MergeIncludes merges each include in patterns onto conf in order and returns
// the result. For glob patterns, only the last match in name order is loaded.
//
// Only services, tasks, commands, and environment variables are merged.
// ServiceDescription, ServiceConfig, and Include fields are ignored.
//
// As MergeIncludes is run on a best-effort basis, Includes that could not be
// loaded are returned as errors in skipped.
func MergeIncludes(conf Config, patterns []string, vars ReplacementVars) (merged *Config, skipped []error) {
	env := make(map[string]string, len(conf.EnvironmentVars))
	for k, v := range conf.EnvironmentVars {
		env[k] = v
	}
	conf.EnvironmentVars = env

	for _, pattern := range patterns {
		path := pathutils.FindLastFile(pattern)
		include, err := load(path, vars, &conf)
		if err != nil {
			skipped = append(skipped, fmt.Errorf("include \"%s\" skipped: %w", path, err))
			continue
		}
		conf.Services = append(conf.Services, include.Services...)
		conf.StartupTasks = append(conf.StartupTasks, include.StartupTasks...)
		conf.ScheduledTasks = append(conf.ScheduledTasks, include.ScheduledTasks...)
		conf.Commands = append(conf.Commands, include.Commands...)
		for k, v := range include.EnvironmentVars {
			conf.EnvironmentVars[k] = v
		}
	}
	return &conf, skipped
}

// LoadConfigNoReplacements parse config similar to LoadConfig but retains any variables found without replacing them.
func LoadConfigNoReplacements(filePath string) (*Config, error) {
	conf, err := LoadConfig(filePath, ReplacementVars{
		ServiceName: "${ServiceName}",
		ServiceRoot: "${ServiceRoot}",
		UserData:    func(string) (string, error) { return userDataVar, nil },
	})
	return conf, err
}

// main is set when loading an include, or nil for the main conf.
func load(path string, vars ReplacementVars, main *Config) (conf *Config, err error) {
	s, err := ioutil.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Special case for an empty file (empty file will raise error with JSON parser)
	if string(s) == "" {
		conf = &Config{}
		conf.applyDefaults()
		return conf, nil
	}

	err = json.Unmarshal(s, &conf)
	if err != nil {
		return nil, err
	}

	subdir := conf.ServiceConfig.UserDataSubdir
	if main != nil {
		subdir = main.userDataSubdir
	}

	replacements := map[string]string{
		"${ServiceName}": jsonEscapeString(vars.ServiceName),
		"${ServiceRoot}": jsonEscapeString(vars.ServiceRoot),
	}
	if strings.Contains(string(s), userDataVar) {
		userData, err := resolveUserData(vars, subdir)
		if err != nil {
			return nil, fmt.Errorf("%s is used in %s but the user data directory could not be resolved: %w", userDataVar, path, err)
		}
		replacements[userDataVar] = jsonEscapeString(userData)
	}
	s = []byte(replaceVars(string(s), replacements))

	err = json.Unmarshal(s, &conf)
	if err != nil {
		return nil, err
	}

	conf.userDataSubdir = subdir
	conf.applyDefaults()

	return conf, nil
}

func (conf *Config) FindCommand(cmdName string) *Command {
	for _, c := range conf.Commands {
		if c.Name == cmdName {
			return &c
		}
	}
	return nil
}

func (conf *Config) validate() error {
	if conf.ServiceDescription.DisplayName == "" {
		return fmt.Errorf("ServiceDescription.DisplayName is required configuration")
	}
	switch conf.ServiceConfig.ServiceLevel {
	case "", "system", "allusers", "user":
	default:
		return fmt.Errorf("ServiceConfig.ServiceLevel must be one of system, allusers or user (got %q)", conf.ServiceConfig.ServiceLevel)
	}
	return nil
}

func (conf *Config) applyDefaults() {
	if conf.ServiceConfig.StopFile == "" {
		conf.ServiceConfig.StopFile = stopFileName
	}
	if conf.ServiceConfig.ReloadFile == "" {
		conf.ServiceConfig.ReloadFile = ReloadFileName
	}

	if conf.ServiceConfig.ServiceLevel == "" && conf.ServiceConfig.UserLevel {
		conf.ServiceConfig.ServiceLevel = "user"
	}

	if conf.ServiceConfig.LogFileMaxSizeMb == 0 {
		conf.ServiceConfig.LogFileMaxSizeMb = 50
	}
	if conf.ServiceConfig.LogFileMaxBackupFiles == 0 {
		conf.ServiceConfig.LogFileMaxBackupFiles = 1
	}

	if conf.EnvironmentVars == nil {
		conf.EnvironmentVars = make(map[string]string)
	}

	// Default graceful is 5 seconds
	for i := range conf.Services {
		if conf.Services[i].GracefulShutdownTimeoutSecs == 0 {
			conf.Services[i].GracefulShutdownTimeoutSecs = 5
		}
	}
}

func replaceVars(in string, replacements map[string]string) (out string) {
	out = in
	for key, value := range replacements {
		out = strings.ReplaceAll(out, key, value)
	}
	return out
}

func resolveUserData(vars ReplacementVars, subdir string) (string, error) {
	if vars.UserData == nil {
		return "", errors.New("no user data directory resolver configured")
	}
	return vars.UserData(subdir)
}

func jsonEscapeString(in string) (out string) {
	// FIXME: We should be a bit smarter
	r := strings.NewReplacer("\\", "\\\\", "\"", "\\\"")
	return r.Replace(in)
}
