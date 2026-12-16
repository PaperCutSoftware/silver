package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/papercutsoftware/silver/service/config"
)

const userDataConf = `{
    "ServiceDescription": {"DisplayName": "Test", "Description": "Test"},
    "ServiceConfig": {
        "LogFile": "${UserData}/logs/${ServiceName}.log",
        "ServiceLevel": "allusers"
    },
    "Services": [{"Path": "v1/child", "Args": ["-dataDir=${UserData}"]}]
}`

func loadUserDataConf(t *testing.T, action string) *config.Config {
	t.Helper()
	return loadUserDataConfFrom(t, action, userDataConf)
}

func loadUserDataConfFrom(t *testing.T, action, mainConf string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "svc.conf")
	if err := os.WriteFile(path, []byte(mainConf), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	conf, _, err := loadConfFrom(path, config.ReplacementVars{
		ServiceName: "svc",
		ServiceRoot: filepath.ToSlash(filepath.Dir(path)),
		UserData:    userDataResolver(action, "svc"),
	})
	if err != nil {
		t.Fatalf("loadConfFrom(%q) error = %v", action, err)
	}
	return conf
}

// Control actions run as root, SYSTEM or an installer account and never use ${UserData}, so they
// must load a conf that uses it even where it can't be resolved.
func TestUserDataResolver_ControlActionsKeepToken(t *testing.T) {
	// Windows: no user data directory to resolve. Unix resolves the home from the uid, which
	// control actions must not need either.
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("APPDATA", "")

	for _, action := range []string{"install", "uninstall", "start", "stop", "startallusers", "stopallusers", "validate"} {
		t.Run(action, func(t *testing.T) {
			conf := loadUserDataConf(t, action)

			if want := config.UserDataVar + "/logs/svc.log"; conf.ServiceConfig.LogFile != want {
				t.Errorf("LogFile = %q, want %q", conf.ServiceConfig.LogFile, want)
			}
			if got := conf.Services[0].Args[0]; got != "-dataDir="+config.UserDataVar {
				t.Errorf("Args[0] = %q, want the token kept", got)
			}
		})
	}
}

// Running the service and the commands it runs resolve ${UserData} for the running user.
func TestUserDataResolver_RunAndCommandResolve(t *testing.T) {
	want, err := config.UserDataDir("svc")
	if err != nil {
		t.Skipf("no user data directory in this environment: %v", err)
	}

	for _, action := range []string{"", "run", "command"} {
		t.Run("action="+action, func(t *testing.T) {
			conf := loadUserDataConf(t, action)

			if strings.Contains(conf.ServiceConfig.LogFile, config.UserDataVar) {
				t.Fatalf("LogFile = %q, want ${UserData} resolved", conf.ServiceConfig.LogFile)
			}
			if got := filepath.Dir(filepath.Dir(conf.ServiceConfig.LogFile)); got != want {
				t.Errorf("LogFile under %q, want %q", got, want)
			}
		})
	}
}

// A bad UserDataSubdir shouldn't block install, uninstall, or stop.
func TestUserDataResolver_ControlActionIgnoresUserDataSubdir(t *testing.T) {
	mainConf := strings.Replace(userDataConf, `"ServiceLevel": "allusers"`, `"ServiceLevel": "allusers", "UserDataSubdir": "../outside"`, 1)

	conf := loadUserDataConfFrom(t, "install", mainConf)

	if want := config.UserDataVar + "/logs/svc.log"; conf.ServiceConfig.LogFile != want {
		t.Errorf("LogFile = %q, want %q", conf.ServiceConfig.LogFile, want)
	}
}
