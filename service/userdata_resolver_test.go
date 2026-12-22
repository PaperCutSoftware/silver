package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/papercutsoftware/silver/service/config"
)

const userDataRootConf = `{
    "ServiceDescription": {"DisplayName": "Test", "Description": "Test"},
    "ServiceConfig": {
        "LogFile": "${UserDataRoot}/Vendor/App/logs/${ServiceName}.log",
        "ServiceLevel": "allusers"
    },
    "Services": [{"Path": "v1/child", "Args": ["-dataDir=${UserDataRoot}/Vendor/App"]}]
}`

func loadUserDataRootConf(t *testing.T, action string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "svc.conf")
	if err := os.WriteFile(path, []byte(userDataRootConf), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	conf, err := config.LoadConfig(path, config.ReplacementVars{
		ServiceName:  "svc",
		ServiceRoot:  filepath.Dir(path),
		UserDataRoot: userDataRootResolver(action),
	})
	if err != nil {
		t.Fatalf("LoadConfig(%q) error = %v", action, err)
	}
	return conf
}

// Control actions run as root, SYSTEM or an installer account and never use ${UserDataRoot}, so they
// must load a conf that uses it even where it can't be resolved.
func TestUserDataRootResolver_ControlActionsKeepToken(t *testing.T) {
	// Windows: no user data directory to resolve. Unix resolves the home from the uid, which
	// control actions must not need either.
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("APPDATA", "")

	for _, action := range []string{"install", "uninstall", "start", "stop", "startallusers", "stopallusers", "validate"} {
		t.Run(action, func(t *testing.T) {
			conf := loadUserDataRootConf(t, action)

			if want := config.UserDataRootVar + "/Vendor/App/logs/svc.log"; conf.ServiceConfig.LogFile != want {
				t.Errorf("LogFile = %q, want %q", conf.ServiceConfig.LogFile, want)
			}
			if got := conf.Services[0].Args[0]; got != "-dataDir="+config.UserDataRootVar+"/Vendor/App" {
				t.Errorf("Args[0] = %q, want the token kept", got)
			}
		})
	}
}

// Running the service and the commands it runs resolve ${UserDataRoot} for the running user.
func TestUserDataRootResolver_RunAndCommandResolve(t *testing.T) {
	base, err := config.UserDataRoot()
	if err != nil {
		t.Skipf("no user data directory in this environment: %v", err)
	}
	want := filepath.Join(base, "Vendor", "App", "logs", "svc.log")

	for _, action := range []string{"", "run", "command"} {
		t.Run("action="+action, func(t *testing.T) {
			conf := loadUserDataRootConf(t, action)

			if got := filepath.Clean(conf.ServiceConfig.LogFile); got != want {
				t.Errorf("LogFile = %q, want %q", got, want)
			}
		})
	}
}
