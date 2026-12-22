package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/papercutsoftware/silver/service/config"
)

const mainConfName = "service.conf"

func mainConf(body string) string {
	if body != "" {
		body = ",\n" + body
	}
	return `{"ServiceDescription": {"DisplayName": "Main", "Description": "Main desc"},
"ServiceConfig": {"LogFile": "main.log"}` + body + "}"
}

func servicePaths(conf *config.Config) []string {
	var out []string
	for _, s := range conf.Services {
		out = append(out, s.Path)
	}
	return out
}

func wantServices(want ...string) func(t *testing.T, root string, conf *config.Config) {
	return func(t *testing.T, root string, conf *config.Config) {
		if got := servicePaths(conf); !reflect.DeepEqual(got, want) {
			t.Errorf("Services = %v, want %v", got, want)
		}
	}
}

func TestReportSkippedIncludes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		skipped []error
		want    []string
	}{
		{name: "none"},
		{
			name:    "two skipped",
			skipped: []error{errors.New(`include "a.conf" skipped: bad`), errors.New(`include "b.conf" skipped: missing`)},
			want:    []string{`WARNING: include "a.conf" skipped: bad`, `WARNING: include "b.conf" skipped: missing`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			reportSkippedIncludes(func(format string, v ...interface{}) {
				got = append(got, fmt.Sprintf(format, v...))
			}, tc.skipped)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLoadConfFrom(t *testing.T) {
	cases := []struct {
		name         string
		files        map[string]string // relative to ServiceRoot; mainConfName is the main conf
		userDataRoot func() (string, error)
		wantErr      bool
		// Paths or patterns relative to ServiceRoot.
		wantSkipped []string
		check       func(t *testing.T, root string, conf *config.Config)
	}{
		{
			name:  "no includes matches LoadConfig",
			files: map[string]string{mainConfName: mainConf(`"Services": [{"Path": "main"}]`)},
			check: func(t *testing.T, root string, conf *config.Config) {
				want, err := config.LoadConfig(filepath.Join(root, mainConfName), config.ReplacementVars{ServiceName: "svc", ServiceRoot: root})
				if err != nil {
					t.Fatalf("LoadConfig: %v", err)
				}
				if !reflect.DeepEqual(conf, want) {
					t.Errorf("got %+v, want %+v", conf, want)
				}
			},
		},
		{
			name: "includes are appended in listed order",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/a.conf", "${ServiceRoot}/b.conf"],
"Services": [{"Path": "main"}], "StartupTasks": [{"Path": "main"}],
"ScheduledTasks": [{"Path": "main", "Schedule": "@daily"}], "Commands": [{"Name": "main", "Path": "main"}]`),
				"a.conf": `{"Services": [{"Path": "a"}], "StartupTasks": [{"Path": "a"}],
"ScheduledTasks": [{"Path": "a", "Schedule": "@daily"}], "Commands": [{"Name": "a", "Path": "a"}]}`,
				"b.conf": `{"Services": [{"Path": "b"}], "StartupTasks": [{"Path": "b"}],
"ScheduledTasks": [{"Path": "b", "Schedule": "@daily"}], "Commands": [{"Name": "b", "Path": "b"}]}`,
			},
			check: func(t *testing.T, root string, conf *config.Config) {
				want := []string{"main", "a", "b"}
				var startup, scheduled, commands []string
				for _, x := range conf.StartupTasks {
					startup = append(startup, x.Path)
				}
				for _, x := range conf.ScheduledTasks {
					scheduled = append(scheduled, x.Path)
				}
				for _, x := range conf.Commands {
					commands = append(commands, x.Name)
				}
				for name, got := range map[string][]string{
					"Services": servicePaths(conf), "StartupTasks": startup,
					"ScheduledTasks": scheduled, "Commands": commands,
				} {
					if !reflect.DeepEqual(got, want) {
						t.Errorf("%s = %v, want %v", name, got, want)
					}
				}
			},
		},
		{
			name: "include env vars override main, later include overrides earlier",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/a.conf", "${ServiceRoot}/b.conf"],
"EnvironmentVars": {"SHARED": "main", "MAIN_ONLY": "main"}`),
				"a.conf": `{"EnvironmentVars": {"SHARED": "a", "A_ONLY": "a"}}`,
				"b.conf": `{"EnvironmentVars": {"SHARED": "b"}}`,
			},
			check: func(t *testing.T, root string, conf *config.Config) {
				want := map[string]string{"SHARED": "b", "MAIN_ONLY": "main", "A_ONLY": "a"}
				if !reflect.DeepEqual(conf.EnvironmentVars, want) {
					t.Errorf("EnvironmentVars = %v, want %v", conf.EnvironmentVars, want)
				}
			},
		},
		{
			name: "glob picks the last match",
			files: map[string]string{
				mainConfName:      mainConf(`"Include": ["${ServiceRoot}/v*/service.conf"]`),
				"v1/service.conf": `{"Services": [{"Path": "v1"}]}`,
				"v2/service.conf": `{"Services": [{"Path": "v2"}]}`,
			},
			check: func(t *testing.T, root string, conf *config.Config) {
				if got := servicePaths(conf); !reflect.DeepEqual(got, []string{"v2"}) {
					t.Errorf("Services = %v, want [v2]", got)
				}
			},
		},
		{
			name: "ServiceName and ServiceRoot replaced in pattern and include",
			files: map[string]string{
				mainConfName:   mainConf(`"Include": ["${ServiceRoot}/${ServiceName}.inc.conf"]`),
				"svc.inc.conf": `{"Services": [{"Path": "${ServiceRoot}/${ServiceName}"}]}`,
			},
			check: func(t *testing.T, root string, conf *config.Config) {
				want := []string{root + "/svc"}
				if got := servicePaths(conf); !reflect.DeepEqual(got, want) {
					t.Errorf("Services = %v, want %v", got, want)
				}
			},
		},
		{
			name: "defaults apply to included services",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/a.conf"]`),
				"a.conf":     `{"Services": [{"Path": "a"}]}`,
			},
			check: func(t *testing.T, root string, conf *config.Config) {
				if got := conf.Services[0].GracefulShutdownTimeoutSecs; got != 5 {
					t.Errorf("GracefulShutdownTimeoutSecs = %d, want 5", got)
				}
			},
		},
		{
			name: "include's description, service config and includes are ignored",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/a.conf"]`),
				"a.conf": `{"ServiceDescription": {"DisplayName": "Other"},
"ServiceConfig": {"LogFile": "other.log", "ServiceLevel": "user"},
"Include": ["${ServiceRoot}/nested.conf"], "Services": [{"Path": "a"}]}`,
				"nested.conf": `{"Services": [{"Path": "nested"}]}`,
			},
			check: func(t *testing.T, root string, conf *config.Config) {
				if conf.ServiceDescription.DisplayName != "Main" {
					t.Errorf("DisplayName = %q, want Main", conf.ServiceDescription.DisplayName)
				}
				if conf.ServiceConfig.LogFile != "main.log" || conf.ServiceConfig.ServiceLevel != "" {
					t.Errorf("ServiceConfig overridden: %+v", conf.ServiceConfig)
				}
				if want := []string{root + "/a.conf"}; !reflect.DeepEqual(conf.Include, want) {
					t.Errorf("Include = %v, want %v", conf.Include, want)
				}
				if got := servicePaths(conf); !reflect.DeepEqual(got, []string{"a"}) {
					t.Errorf("Services = %v, want [a] (no nested include)", got)
				}
			},
		},
		{
			name: "empty include loads",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/empty.conf"], "Services": [{"Path": "main"}]`),
				"empty.conf": "",
			},
			check: func(t *testing.T, root string, conf *config.Config) {
				if got := servicePaths(conf); !reflect.DeepEqual(got, []string{"main"}) {
					t.Errorf("Services = %v, want [main]", got)
				}
			},
		},
		{
			name: "FindCommand finds included commands, first duplicate wins",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/a.conf"], "Commands": [{"Name": "dup", "Path": "main"}]`),
				"a.conf":     `{"Commands": [{"Name": "dup", "Path": "a"}, {"Name": "inc", "Path": "a"}]}`,
			},
			check: func(t *testing.T, root string, conf *config.Config) {
				if c := conf.FindCommand("inc"); c == nil || c.Path != "a" {
					t.Errorf("FindCommand(inc) = %+v, want path a", c)
				}
				if c := conf.FindCommand("dup"); c == nil || c.Path != "main" {
					t.Errorf("FindCommand(dup) = %+v, want path main", c)
				}
			},
		},

		// Main conf errors stay fatal.
		{name: "main conf missing", files: map[string]string{}, wantErr: true},
		{name: "main conf invalid JSON", files: map[string]string{mainConfName: `{"ServiceDescription": `}, wantErr: true},
		{name: "main conf null", files: map[string]string{mainConfName: "null"}, wantErr: true},
		{name: "main conf missing DisplayName", files: map[string]string{mainConfName: `{"ServiceDescription": {"Description": "x"}}`}, wantErr: true},
		{name: "main conf invalid ServiceLevel", files: map[string]string{
			mainConfName: `{"ServiceDescription": {"DisplayName": "x"}, "ServiceConfig": {"ServiceLevel": "bogus"}}`,
		}, wantErr: true},

		// Bad includes are skipped; the main conf and other includes still load.
		{
			name: "include invalid JSON",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/a.conf", "${ServiceRoot}/b.conf"], "Services": [{"Path": "main"}]`),
				"a.conf":     `{"Services": [`,
				"b.conf":     `{"Services": [{"Path": "b"}]}`,
			},
			wantSkipped: []string{"a.conf"},
			check:       wantServices("main", "b"),
		},
		{
			name: "include wrong field types",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/a.conf"], "Services": [{"Path": "main"}]`),
				"a.conf":     `{"Services": "a"}`,
			},
			wantSkipped: []string{"a.conf"},
			check:       wantServices("main"),
		},
		{
			name: "include null",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/a.conf"], "Services": [{"Path": "main"}]`),
				"a.conf":     "null",
			},
			wantSkipped: []string{"a.conf"},
			check:       wantServices("main"),
		},
		{
			name: "include missing",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/missing.conf"], "Services": [{"Path": "main"}]`),
			},
			wantSkipped: []string{"missing.conf"},
			check:       wantServices("main"),
		},
		{
			name: "include glob matches nothing",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/v*/service.conf"], "Services": [{"Path": "main"}]`),
			},
			wantSkipped: []string{"v*/service.conf"},
			check:       wantServices("main"),
		},
		{
			name: "include uses unresolvable UserDataRoot",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/a.conf"], "Services": [{"Path": "main"}]`),
				"a.conf":     `{"Services": [{"Path": "${UserDataRoot}/a"}]}`,
			},
			userDataRoot: func() (string, error) { return "", errors.New("no home") },
			wantSkipped:  []string{"a.conf"},
			check:        wantServices("main"),
		},
		{
			name: "main conf updater task survives a corrupt include",
			files: map[string]string{
				mainConfName: mainConf(`"Include": ["${ServiceRoot}/v*/service.conf"],
"ScheduledTasks": [{"Path": "updater", "Schedule": "@hourly"}]`),
				"v1/service.conf": `{"ScheduledTasks": [{"Path": "v1-task", "Schedule": "@daily"}]}`,
				"v2/service.conf": `{"ScheduledTasks": [`,
			},
			wantSkipped: []string{"v2/service.conf"},
			check: func(t *testing.T, root string, conf *config.Config) {
				if len(conf.ScheduledTasks) != 1 || conf.ScheduledTasks[0].Path != "updater" {
					t.Errorf("ScheduledTasks = %+v, want only the updater", conf.ScheduledTasks)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for name, content := range tc.files {
				path := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0644); err != nil {
					t.Fatal(err)
				}
			}
			// Forward slashes keep JSON escaping and expected paths simple on Windows.
			root = filepath.ToSlash(root)

			conf, skipped, err := loadConfFrom(filepath.Join(root, mainConfName), config.ReplacementVars{
				ServiceName:  "svc",
				ServiceRoot:  root,
				UserDataRoot: tc.userDataRoot,
			})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got conf %+v", conf)
				}
				return
			}
			if err != nil {
				t.Fatalf("loadConfFrom: %v", err)
			}
			if len(skipped) != len(tc.wantSkipped) {
				t.Fatalf("skipped = %v, want %d", skipped, len(tc.wantSkipped))
			}
			for i, rel := range tc.wantSkipped {
				if want := `include "` + root + "/" + rel + `" skipped: `; !strings.HasPrefix(filepath.ToSlash(skipped[i].Error()), want) {
					t.Errorf("skipped[%d] = %q, want prefix %q", i, skipped[i], want)
				}
			}
			tc.check(t, root, conf)
		})
	}
}
