// SILVER - Service Wrapper
//
// Copyright (c) 2014-2016 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.
package config_test

import (
	"errors"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/papercutsoftware/silver/service/config"
)

func TestLoadConfig_MissingFileShouldRaiseError(t *testing.T) {
	_, err := config.LoadConfig("invalid.conf", config.ReplacementVars{})
	if err == nil {
		t.Error("Expect error on missing file")
	}
}

func TestLocalConfig_ValidConfig(t *testing.T) {
	// Arrange
	testConfig := `
    {
        "ServiceDescription" : {
            "DisplayName" : "My Service",
            "Description" : "My Service Desc"
        },
        "ServiceConfig" : {
            "StopFile" : ".stop",
            "ReloadFile" : ".reload",
            "LogFile" : "${ServiceName}.log",
            "PidFile" : "${ServiceName}.pid"
        },
		"Include" : [
			"${ServiceRoot}/v*/include.conf",
			"${ServiceRoot}/other-v*/other.conf"
		],
        "Services" : [
            {
                "Path" : "test/path/1",
                "Args" : ["arg1", "arg2"],
                "GracefulShutdownTimeoutSecs" : 12,
                "MaxCrashCountPerHour" : 999,
                "RestartDelaySecs" : 1,
                "MonitorPing" : {
                    "URL" : "http://localhost:80/login",
                    "IntervalSecs" : 30,
                    "TimeoutSecs" : 10,
                    "RestartOnFailureCount" : 3
                }
            },
            {
                "Path" : "test/path/2"
            }
        ],
        "StartupTasks" : [
            {
                "Path" : "mypath",
                "Args" : ["arg1", "arg2"],
                "Async" : false,
                "TimeoutSecs" : 1,
                "StartupDelaySecs" : 2,
                "StartupRandomDelaySecs" : 0
            }
        ],
		"EnvironmentVars" : {
			"MY_VAR1" : "MyValue1",
			"MY_VAR2" : "MyValue2"
		},
        "ScheduledTasks" : [
            {
                "Schedule" : "0 30 * * * *",
                "Path" : "mypath",
                "Args" : ["arg1", "arg2"],
                "TimeoutSecs" : 1,
                "StartupDelaySecs" : 2,
                "StartupRandomDelaySecs" : 0
            },
            {
                "Schedule" : "0 30 * * * *",
                "Path" : "scheduled/task/2",
                "Args" : ["arg1", "arg2"],
                "TimeoutSecs" : 999,
                "StartupDelaySecs" : 2
            }
        ],
        "Commands" : [
            {
                "Name" : "mycmd",
                "Path" : "mypath",
                "Args" : ["${ServiceRoot}/arg1", "arg2"],
                "TimeoutSecs" : 1
            },
            {
                "Name" : "mycmd2",
                "Path" : "mypath2",
                "TimeoutSecs" : 1
            }
        ]
    }`
	tmpFile := writeTestConfig(t, testConfig)
	defer os.Remove(tmpFile)

	vars := config.ReplacementVars{
		ServiceName: "MyServiceName",
		ServiceRoot: `C:\ProgramFiles\MyService`,
	}

	// Act
	c, err := config.LoadConfig(tmpFile, vars)

	// Assert
	if err != nil {
		t.Errorf("Error loading config: %v", err)
	}

	if !strings.Contains(c.ServiceConfig.LogFile, ".log") {
		t.Error("Problem extracting LogFile with variable replaement")
	}

	if strings.Contains(c.ServiceConfig.LogFile, "{ServiceName}") {
		t.Error("Variable replaement did not happen")
	}

	if !strings.Contains(c.Include[0], "include.conf") {
		t.Error("Expected include")
	}

	if c.Services[0].Path != "test/path/1" {
		t.Error("Problem extracting path")
	}

	if c.Services[0].Args[0] != "arg1" {
		t.Error("Problem extracting arg")
	}

	if c.Services[0].Args[0] != "arg1" {
		t.Error("Problem extracting arg")
	}

	if c.Services[0].MaxCrashCountPerHour != 999 {
		t.Error("MaxCrashCountPerHour field not parsed correctly")
	}

	if c.ScheduledTasks[1].Path != "scheduled/task/2" {
		t.Error("Problem extracting schedule task path")
	}

	if len(c.EnvironmentVars) != 2 {
		t.Errorf("Expected 2 EnvironmentVars, got %d", len(c.EnvironmentVars))
	}

	if c.EnvironmentVars["MY_VAR1"] != "MyValue1" {
		t.Error("Expected EnvironmentVars")
	}

	cmdArg := c.Commands[0].Args[0]
	if strings.Contains(cmdArg, "ServiceRoot") {
		t.Error(fmt.Sprintf("${ServiceRoot} replacement did not work. Got %s", cmdArg))
	}

}

func TestLocalConfig_Defaults_OK(t *testing.T) {
	// Arrange
	testConfig := `
    {
        "ServiceDescription" : {
            "DisplayName" : "My Service",
            "Description" : "My Service Desc"
        },
        "Services" : [
            {
                "Path" : "test/path/1"
            },
            {
                "Path" : "test/path/2"
            }
        ]
    }`
	tmpFile := writeTestConfig(t, testConfig)
	defer os.Remove(tmpFile)

	vars := config.ReplacementVars{
		ServiceName: "MyServiceName",
		ServiceRoot: `C:\ProgramFiles\MyService`,
	}

	// Act
	c, err := config.LoadConfig(tmpFile, vars)

	// Assert
	if err != nil {
		t.Errorf("Error loading config: %v", err)
	}

	if !strings.Contains(c.ServiceConfig.StopFile, ".stop") {
		t.Error("Expected default StopFile=.stop")
	}

	for _, service := range c.Services {
		if service.GracefulShutdownTimeoutSecs != 5 {
			t.Error("Expected default GracefulShutdownTimeoutSecs=5")
		}
	}
}

func TestLoadConfig_MinimalConfig(t *testing.T) {
	// Arrange
	testConfig := `
    {
        "ServiceDescription" : {
            "DisplayName" : "My Service",
            "Description" : "My Service Desc"
        },
        "Services" : [
            {
                "Path" : "test/path/1"
            }
        ]
    }`
	tmpFile := writeTestConfig(t, testConfig)
	defer os.Remove(tmpFile)

	vars := config.ReplacementVars{
		ServiceName: "MyServiceName",
		ServiceRoot: `C:\ProgramFiles\MyService`,
	}

	// Act
	c, err := config.LoadConfig(tmpFile, vars)

	// Assert
	if err != nil {
		t.Errorf("Error loading config: %v", err)
	}

	if c.Services[0].Path != "test/path/1" {
		t.Error("Problem extracting path")
	}

	if len(c.EnvironmentVars) != 0 {
		t.Error("Expected no environment")
	}
}

func TestLoadConfig_IncompleteConfig_ShouldError(t *testing.T) {
	// Arrange
	testConfig := `
    {
        "ServiceDescription" : {
            "DisplayName" : "My Service",
            "Description" : "My Service Desc"
        },
        "ServiceConfig" : {
            "StopFile" : ".stop",
            "ReloadFile" : ".reload",
            "LogFile" : "${ServiceName}.log",
            "PidFile" : "${ServiceName}.pid"
        },
        "Services" : [
            {
                "Path" : "test/path/1",
                "Args" : ["arg1", "arg2"],
                "GracefulShutdownTimeoutSecs" : 12,
                "MaxCrashCountPerHour" : 999,
                "RestartDelaySecs" : 1,
                "MonitorPing" : {
                    "URL" : "http://localhost:80/login",
                    "IntervalSecs" : 30,
                    "TimeoutSecs" : 10,
                    "RestartOnFailureCount" : 3
                }
            },
            {
                "Path" : "test/path/2"
            }
        ]
    }`
	tmpFile := writeTestConfig(t, testConfig)
	defer os.Remove(tmpFile)

	// Act
	c, err := config.LoadConfig(tmpFile, config.ReplacementVars{})

	// Assert
	if err != nil {
		t.Errorf("Error loading config: %v", err)
	}

	if len(c.Commands) != 0 {
		t.Error("Expected zero commands")
	}
}

const userDataRootTestConfig = `
    {
        "ServiceDescription" : {
            "DisplayName" : "My Service"
        },
        "ServiceConfig" : {
            "LogFile" : "${UserDataRoot}/${ServiceName}/logs/${ServiceName}.log"
        },
        "Services" : [
            {
                "Path" : "${ServiceRoot}/v*/my-service",
                "Args" : ["-dataDir=${UserDataRoot}/${ServiceName}"]
            }
        ]
    }`

func TestLoadConfig_UserDataRoot_Replaced(t *testing.T) {
	// Arrange
	file := writeTestConfig(t, userDataRootTestConfig)
	defer os.Remove(file)
	vars := config.ReplacementVars{
		ServiceName:  "MyServiceName",
		ServiceRoot:  `C:\Program Files\MyService`,
		UserDataRoot: func() (string, error) { return `C:\Users\bob\AppData\Local`, nil },
	}

	// Act
	conf, err := config.LoadConfig(file, vars)

	// Assert
	if err != nil {
		t.Fatalf("Error loading config: %v", err)
	}
	if want := `C:\Users\bob\AppData\Local/MyServiceName/logs/MyServiceName.log`; conf.ServiceConfig.LogFile != want {
		t.Errorf("LogFile = %q, want %q", conf.ServiceConfig.LogFile, want)
	}
	if want := `-dataDir=C:\Users\bob\AppData\Local/MyServiceName`; conf.Services[0].Args[0] != want {
		t.Errorf("Args[0] = %q, want %q", conf.Services[0].Args[0], want)
	}
}

func TestLoadConfig_UserDataRoot_UsedButUnresolved_ShouldError(t *testing.T) {
	// Arrange
	file := writeTestConfig(t, userDataRootTestConfig)
	defer os.Remove(file)

	// Act
	_, err := config.LoadConfig(file, config.ReplacementVars{ServiceName: "MyServiceName"})

	// Assert
	if err == nil || !strings.Contains(err.Error(), "${UserDataRoot}") {
		t.Errorf("Expected ${UserDataRoot} error, got %v", err)
	}
}

func TestLoadConfig_UserDataRoot_UnusedAndUnresolved_OK(t *testing.T) {
	// Arrange
	file := writeTestConfig(t, `{"ServiceDescription" : {"DisplayName" : "My Service"}}`)
	defer os.Remove(file)

	// Act
	_, err := config.LoadConfig(file, config.ReplacementVars{ServiceName: "MyServiceName"})

	// Assert
	if err != nil {
		t.Errorf("Error loading config: %v", err)
	}
}

func TestLoadConfig_UserDataRoot_ResolverError_Reported(t *testing.T) {
	// Arrange
	file := writeTestConfig(t, userDataRootTestConfig)
	defer os.Remove(file)
	vars := config.ReplacementVars{
		ServiceName:  "MyServiceName",
		UserDataRoot: func() (string, error) { return "", errors.New("no home directory") },
	}

	// Act
	_, err := config.LoadConfig(file, vars)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "no home directory") {
		t.Errorf("Expected resolver error to be reported, got %v", err)
	}
}

func TestLoadConfig_UserDataRoot_Unused_ResolverNotCalled(t *testing.T) {
	// Arrange
	file := writeTestConfig(t, `{"ServiceDescription" : {"DisplayName" : "My Service"}}`)
	defer os.Remove(file)
	called := false
	vars := config.ReplacementVars{
		ServiceName:  "MyServiceName",
		UserDataRoot: func() (string, error) { called = true; return "", errors.New("should not be called") },
	}

	// Act
	_, err := config.LoadConfig(file, vars)

	// Assert
	if err != nil {
		t.Errorf("Error loading config: %v", err)
	}
	if called {
		t.Error("UserDataRoot resolver called for a conf that doesn't use ${UserDataRoot}")
	}
}

func TestLoadConfigNoReplacements_KeepsUserDataRoot(t *testing.T) {
	// Arrange
	file := writeTestConfig(t, userDataRootTestConfig)
	defer os.Remove(file)

	// Act
	conf, err := config.LoadConfigNoReplacements(file)

	// Assert
	if err != nil {
		t.Fatalf("Error loading config: %v", err)
	}
	if want := "${UserDataRoot}/${ServiceName}/logs/${ServiceName}.log"; conf.ServiceConfig.LogFile != want {
		t.Errorf("LogFile = %q, want %q", conf.ServiceConfig.LogFile, want)
	}
}

func TestMergeIncludes(t *testing.T) {
	include := func(name string) string {
		return fmt.Sprintf(`{"Services": [{"Path": %q}], "EnvironmentVars": {%q: "set"}}`, name, name)
	}
	cases := []struct {
		name         string
		files        map[string]string
		patterns     []string // relative to the temp dir
		userDataRoot func() (string, error)
		wantServices []string
		wantSkipped  []string // paths named by the skipped errors, relative to the temp dir
	}{
		{
			name:         "all includes valid",
			files:        map[string]string{"a.conf": include("a"), "b.conf": include("b"), "c.conf": include("c")},
			patterns:     []string{"a.conf", "b.conf", "c.conf"},
			wantServices: []string{"a", "b", "c"},
		},
		{
			name:         "UserDataRoot replaced in include",
			files:        map[string]string{"a.conf": `{"Services": [{"Path": "${UserDataRoot}/a"}]}`},
			patterns:     []string{"a.conf"},
			userDataRoot: func() (string, error) { return "/data", nil },
			wantServices: []string{"/data/a"},
		},
		{
			name:         "invalid JSON in middle include",
			files:        map[string]string{"a.conf": include("a"), "b.conf": `{"Services": [`, "c.conf": include("c")},
			patterns:     []string{"a.conf", "b.conf", "c.conf"},
			wantServices: []string{"a", "c"},
			wantSkipped:  []string{"b.conf"},
		},
		{
			name:         "wrong field types",
			files:        map[string]string{"a.conf": include("a"), "b.conf": `{"Services": "b", "EnvironmentVars": {"b": "set"}}`},
			patterns:     []string{"a.conf", "b.conf"},
			wantServices: []string{"a"},
			wantSkipped:  []string{"b.conf"},
		},
		{
			name:         "file missing",
			files:        map[string]string{"a.conf": include("a")},
			patterns:     []string{"missing.conf", "a.conf"},
			wantServices: []string{"a"},
			wantSkipped:  []string{"missing.conf"},
		},
		{
			name:         "glob with no match",
			files:        map[string]string{"a.conf": include("a")},
			patterns:     []string{"v*/service.conf", "a.conf"},
			wantServices: []string{"a"},
			wantSkipped:  []string{"v*/service.conf"},
		},
		{
			name:         "malformed pattern",
			files:        map[string]string{"a.conf": include("a")},
			patterns:     []string{"[", "a.conf"},
			wantServices: []string{"a"},
			wantSkipped:  []string{"["},
		},
		{
			name: "UserDataRoot unresolvable",
			files: map[string]string{
				"a.conf": include("a"),
				"b.conf": `{"Services": [{"Path": "${UserDataRoot}/b"}], "EnvironmentVars": {"b": "set"}}`,
			},
			patterns:     []string{"a.conf", "b.conf"},
			userDataRoot: func() (string, error) { return "", errors.New("no home") },
			wantServices: []string{"a"},
			wantSkipped:  []string{"b.conf"},
		},
		{
			name:         "empty include",
			files:        map[string]string{"a.conf": include("a"), "empty.conf": ""},
			patterns:     []string{"a.conf", "empty.conf"},
			wantServices: []string{"a"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range tc.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
					t.Fatal(err)
				}
			}
			var patterns []string
			for _, p := range tc.patterns {
				patterns = append(patterns, filepath.Join(dir, filepath.FromSlash(p)))
			}
			base := config.Config{
				Services:        []config.Service{},
				EnvironmentVars: map[string]string{"base": "set"},
			}

			merged, skipped := config.MergeIncludes(base, patterns, config.ReplacementVars{UserDataRoot: tc.userDataRoot})

			var gotServices []string
			for _, s := range merged.Services {
				gotServices = append(gotServices, s.Path)
			}
			if fmt.Sprint(gotServices) != fmt.Sprint(tc.wantServices) {
				t.Errorf("Services = %v, want %v", gotServices, tc.wantServices)
			}
			// Each include sets an env var named after its service, so any other name came from a skipped include.
			for name := range merged.EnvironmentVars {
				if name != "base" && !strings.Contains(" "+strings.Join(gotServices, " ")+" ", " "+name+" ") {
					t.Errorf("EnvironmentVars has %q from a skipped include", name)
				}
			}
			if len(skipped) != len(tc.wantSkipped) {
				t.Fatalf("skipped = %v, want %d errors", skipped, len(tc.wantSkipped))
			}
			for i, rel := range tc.wantSkipped {
				prefix := `include "` + filepath.Join(dir, filepath.FromSlash(rel)) + `" skipped: `
				if !strings.HasPrefix(skipped[i].Error(), prefix) {
					t.Errorf("skipped[%d] = %q, want prefix %q", i, skipped[i], prefix)
				}
			}
			if len(base.Services) != 0 || len(base.EnvironmentVars) != 1 {
				t.Errorf("input Config mutated: %+v", base)
			}
		})
	}
}

func writeTestConfig(t *testing.T, config string) string {
	tmpFile, err := ioutil.TempFile("", "test-config")
	if err != nil {
		t.Fatalf("Unable to write test config: %v", err)
	}
	defer tmpFile.Close()
	_, err = tmpFile.WriteString(config)
	if err != nil {
		t.Fatalf("Unable to write test config: %v", err)
	}
	return tmpFile.Name()
}

func FuzzLoadConfig_SubstitutionRoundTrip(f *testing.F) {
	f.Add("svc", `C:\Program Files\MyService`, `C:\Users\bob\AppData\Local\`)
	f.Add("svc", "/opt/my service", "/home/a/${ServiceName}")
	f.Add("${ServiceRoot}", "${UserDataRoot}", "${ServiceName}")
	f.Add(`quote"name`, "back\\slash", "ctrl\x00\n\t\x1f")
	f.Add("<&>", "\u2028", "")
	f.Fuzz(func(t *testing.T, name, root, userDataRoot string) {
		if !utf8.ValidString(name) || !utf8.ValidString(root) || !utf8.ValidString(userDataRoot) {
			t.Skip()
		}
		file := filepath.Join(t.TempDir(), "test.conf")
		conf := `{
			"ServiceDescription": {"DisplayName": "My Service"},
			"Services": [{"Path": "${ServiceName}", "Args": ["${ServiceRoot}", "${UserDataRoot}"]}]
		}`
		if err := os.WriteFile(file, []byte(conf), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		got, err := config.LoadConfig(file, config.ReplacementVars{
			ServiceName:  name,
			ServiceRoot:  root,
			UserDataRoot: func() (string, error) { return userDataRoot, nil },
		})

		if err != nil {
			t.Fatalf("LoadConfig(%q, %q, %q): %v", name, root, userDataRoot, err)
		}
		svc := got.Services[0]
		if svc.Path != name || svc.Args[0] != root || svc.Args[1] != userDataRoot {
			t.Errorf("got (%q, %q, %q), want (%q, %q, %q)",
				svc.Path, svc.Args[0], svc.Args[1], name, root, userDataRoot)
		}
	})
}
