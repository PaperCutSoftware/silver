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

// UserDataRootVar is the ${UserDataRoot} token, for callers that keep it unresolved.
const UserDataRootVar = "${UserDataRoot}"

type Config struct {
	ServiceDescription ServiceDescription
	ServiceConfig      ServiceConfig
	Include            []string
	EnvironmentVars    map[string]string
	Services           []Service
	StartupTasks       []StartupTask
	ScheduledTasks     []ScheduledTask
	Commands           []Command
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
	// UserDataRoot resolves ${UserDataRoot}. It's only called if a conf uses ${UserDataRoot}; nil means unavailable.
	UserDataRoot func() (string, error)
}

// LoadConfig parses config.
func LoadConfig(path string, vars ReplacementVars) (conf *Config, err error) {
	if !osutils.FileExists(path) {
		return nil, fmt.Errorf("The conf file does not exist. Please put the configuration file here: %s", path)
	}
	conf, err = load(path, vars)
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
		include, err := load(path, vars)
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
		ServiceName:  "${ServiceName}",
		ServiceRoot:  "${ServiceRoot}",
		UserDataRoot: func() (string, error) { return UserDataRootVar, nil },
	})
	return conf, err
}

func load(path string, vars ReplacementVars) (conf *Config, err error) {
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

	replacements := map[string]string{
		"${ServiceName}": jsonEscapeString(vars.ServiceName),
		"${ServiceRoot}": jsonEscapeString(vars.ServiceRoot),
	}
	if strings.Contains(string(s), UserDataRootVar) {
		userDataRoot, err := resolveUserDataRoot(vars)
		if err != nil {
			return nil, fmt.Errorf("%s is used in %s but the user data root could not be resolved: %w", UserDataRootVar, path, err)
		}
		replacements[UserDataRootVar] = jsonEscapeString(userDataRoot)
	}
	s = []byte(replaceVars(string(s), replacements))

	err = json.Unmarshal(s, &conf)
	if err != nil {
		return nil, err
	}

	if conf == nil {
		return nil, errors.New("config must be a JSON object, not null")
	}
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

func replaceVars(in string, replacements map[string]string) string {
	pairs := make([]string, 0, 2*len(replacements)) // only run a single substitution pass
	for key, value := range replacements {
		pairs = append(pairs, key, value)
	}
	return strings.NewReplacer(pairs...).Replace(in)
}

func resolveUserDataRoot(vars ReplacementVars) (string, error) {
	if vars.UserDataRoot == nil {
		return "", errors.New("no user data root resolver configured")
	}
	return vars.UserDataRoot()
}

func jsonEscapeString(in string) string {
	quoted, _ := json.Marshal(in)
	return string(quoted[1 : len(quoted)-1])
}
