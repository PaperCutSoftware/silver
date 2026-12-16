// SILVER - Service Wrapper
//
// Copyright (c) 2014-2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.

package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/papercutsoftware/silver/service/config"
)

const subdirMainConf = `{
    "ServiceDescription": {"DisplayName": "Test"},
    "ServiceConfig": {
        "LogFile": "${UserData}/logs/${ServiceName}.log",
        "UserDataSubdir": "MyCompany/My App"
    },
    "Include": ["${ServiceRoot}/v1/sub.conf"]
}`

const subdirInclude = `{"Services": [{"Path": "v1/child", "Args": ["-dataDir=${UserData}"]}]}`

func subdirMainConfWith(subdir string) string {
	return strings.Replace(subdirMainConf, `"MyCompany/My App"`, `"`+subdir+`"`, 1)
}

func loadWithIncludes(t *testing.T, mainConf string, includes map[string]string, userData func(string) (string, error)) (*config.Config, []error, error) {
	t.Helper()
	root := t.TempDir()
	for name, content := range includes {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(root, "svc.conf")
	if err := os.WriteFile(path, []byte(mainConf), 0644); err != nil {
		t.Fatal(err)
	}
	vars := config.ReplacementVars{
		ServiceName: "svc",
		// Forward slashes keep JSON escaping simple on Windows.
		ServiceRoot: filepath.ToSlash(root),
		UserData:    userData,
	}
	conf, err := config.LoadConfig(path, vars)
	if err != nil {
		return nil, nil, err
	}
	merged, skipped := config.MergeIncludes(*conf, conf.Include, vars)
	return merged, skipped, nil
}

func userDataDirOrSkip(t *testing.T, subdir string) string {
	t.Helper()
	dir, err := config.UserDataDir(subdir)
	if err != nil {
		t.Skipf("no user data directory in this environment: %v", err)
	}
	return dir
}

func TestUserDataSubdir_MainConfAndIncludes(t *testing.T) {
	want := userDataDirOrSkip(t, filepath.Join("MyCompany", "My App"))

	conf, skipped, err := loadWithIncludes(t, subdirMainConf, map[string]string{"v1/sub.conf": subdirInclude}, config.UserDataResolver("svc"))

	if err != nil || len(skipped) != 0 {
		t.Fatalf("err = %v, skipped = %v; want neither", err, skipped)
	}
	if got := filepath.Dir(filepath.Dir(conf.ServiceConfig.LogFile)); got != want {
		t.Errorf("LogFile under %q, want %q", got, want)
	}
	if len(conf.Services) != 1 || conf.Services[0].Args[0] != "-dataDir="+want {
		t.Errorf("Services = %+v, want the include's service with -dataDir=%s", conf.Services, want)
	}
}

func TestUserDataSubdir_UnsetUsesServiceName(t *testing.T) {
	want := userDataDirOrSkip(t, "svc")
	mainConf := strings.Replace(subdirMainConf, `,
        "UserDataSubdir": "MyCompany/My App"`, "", 1)

	conf, skipped, err := loadWithIncludes(t, mainConf, map[string]string{"v1/sub.conf": subdirInclude}, config.UserDataResolver("svc"))

	if err != nil || len(skipped) != 0 {
		t.Fatalf("err = %v, skipped = %v; want neither", err, skipped)
	}
	if len(conf.Services) != 1 || conf.Services[0].Args[0] != "-dataDir="+want {
		t.Errorf("Services = %+v, want -dataDir=%s", conf.Services, want)
	}
}

func TestUserDataSubdir_ServiceNameReplaced(t *testing.T) {
	want := userDataDirOrSkip(t, filepath.Join("MyCompany", "svc"))

	conf, _, err := loadWithIncludes(t, subdirMainConfWith("MyCompany/${ServiceName}"), nil, config.UserDataResolver("svc"))

	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := filepath.Dir(filepath.Dir(conf.ServiceConfig.LogFile)); got != want {
		t.Errorf("LogFile under %q, want %q", got, want)
	}
}

func TestUserDataSubdir_IncludeOwnValueIgnored(t *testing.T) {
	want := userDataDirOrSkip(t, filepath.Join("MyCompany", "My App"))
	include := `{"ServiceConfig": {"UserDataSubdir": "Other"}, "Services": [{"Path": "v1/child", "Args": ["-dataDir=${UserData}"]}]}`

	conf, skipped, err := loadWithIncludes(t, subdirMainConf, map[string]string{"v1/sub.conf": include}, config.UserDataResolver("svc"))

	if err != nil || len(skipped) != 0 {
		t.Fatalf("err = %v, skipped = %v; want neither", err, skipped)
	}
	if len(conf.Services) != 1 || conf.Services[0].Args[0] != "-dataDir="+want {
		t.Errorf("Services = %+v, want -dataDir=%s", conf.Services, want)
	}
}

func TestUserDataSubdir_ResolverGetsValueAsWritten(t *testing.T) {
	var got []string
	record := func(subdir string) (string, error) {
		got = append(got, subdir)
		return "/data", nil
	}

	_, skipped, err := loadWithIncludes(t, subdirMainConfWith("MyCompany/${ServiceName}"), map[string]string{"v1/sub.conf": subdirInclude}, record)

	if err != nil || len(skipped) != 0 {
		t.Fatalf("err = %v, skipped = %v; want neither", err, skipped)
	}
	want := []string{"MyCompany/${ServiceName}", "MyCompany/${ServiceName}"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("resolver got %q, want %q (main conf, then include)", got, want)
	}
}

func TestUserDataSubdir_InvalidFailsLoad(t *testing.T) {
	_, _, err := loadWithIncludes(t, subdirMainConfWith("../outside"), nil, config.UserDataResolver("svc"))

	if err == nil || !strings.Contains(err.Error(), "UserDataSubdir") {
		t.Errorf("err = %v, want an error naming UserDataSubdir", err)
	}
}

func TestUserDataSubdir_UnusedIgnored(t *testing.T) {
	mainConf := `{
    "ServiceDescription": {"DisplayName": "Test"},
    "ServiceConfig": {"LogFile": "${ServiceRoot}/svc.log", "UserDataSubdir": "../outside"}
}`

	_, _, err := loadWithIncludes(t, mainConf, nil, config.UserDataResolver("svc"))

	if err != nil {
		t.Errorf("LoadConfig: %v, want no error", err)
	}
}

// Control actions and the updater must still be able to load a conf with a bad UserDataSubdir.
func TestLoadConfig_UserDataSubdir_NotValidated(t *testing.T) {
	file := writeTestConfig(t, `{"ServiceDescription": {"DisplayName": "My Service"}, "ServiceConfig": {"UserDataSubdir": "../outside"}}`)
	defer os.Remove(file)

	for name, load := range map[string]func() (*config.Config, error){
		"LoadConfig": func() (*config.Config, error) {
			return config.LoadConfig(file, config.ReplacementVars{ServiceName: "MyServiceName"})
		},
		"LoadConfigNoReplacements": func() (*config.Config, error) { return config.LoadConfigNoReplacements(file) },
	} {
		t.Run(name, func(t *testing.T) {
			conf, err := load()

			if err != nil {
				t.Fatalf("error = %v, want none", err)
			}
			if conf.ServiceConfig.UserDataSubdir != "../outside" {
				t.Errorf("UserDataSubdir = %q, want it kept", conf.ServiceConfig.UserDataSubdir)
			}
		})
	}
}

func TestResolveUserDataSubdir(t *testing.T) {
	tests := []struct {
		name, subdir, want string
		wantErr            bool
	}{
		{"unset uses the service name", "", "MyServiceName", false},
		{"single folder", "MyCompany", "MyCompany", false},
		{"nested folders", "MyCompany/My Service", "MyCompany/My Service", false},
		{"ServiceName replaced", "MyCompany/${ServiceName}", "MyCompany/MyServiceName", false},
		{"absolute", "/Library/MyCompany", "", true},
		{"parent", "../MyCompany", "", true},
		{"escapes via nested parent", "MyCompany/../../x", "", true},
		{"dot is the base folder", ".", "", true},
		{"dot slash is the base folder", "./", "", true},
		{"cleans to the base folder", "MyCompany/..", "", true},
		{"backslash", `MyCompany\My Service`, "", true},
		{"leading backslash", `\Library\MyCompany`, "", true},
		{"drive relative", "C:MyCompany", "", true},
		{"ServiceRoot unsupported", "MyCompany/${ServiceRoot}", "", true},
		{"UserData unsupported", "${UserData}/x", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.ResolveUserDataSubdir(tt.subdir, "MyServiceName")

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if err != nil && !strings.Contains(err.Error(), "UserDataSubdir") {
				t.Errorf("error %q should name UserDataSubdir", err)
			}
		})
	}
}
