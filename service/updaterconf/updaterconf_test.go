// SILVER - Service Wrapper
//
// Copyright (c) 2021 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.
//

package updaterconf_test

import (
	"github.com/papercutsoftware/silver/lib/osutils"
	"github.com/papercutsoftware/silver/service/config"
	"github.com/papercutsoftware/silver/service/updaterconf"
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUpdateDisableEnableRoundTrip(t *testing.T) {
	str := `{
	"ServiceDescription": {
        "DisplayName": "The Simple Service",
        "Description": "Simple service with update"
    },
    "Services": [
        {
            "Path": "simple-server.exe"
        }
    ],
	"StartupTasks": [
        {
            "Path": "my-updater.exe",
            "Args": ["https://my-update.acme.com/product-version/v1/check-update/"]
        }
	]
}`
	file, err := createConf(t, str)
	if err != nil {
		t.Errorf("Failed to create conf file: %v", err)
	}
	defer func() { _ = os.Remove(file.Name()) }()

	silverDir := filepath.Dir(file.Name())
	updaterConf, err := updaterconf.Create(silverDir, file.Name(), "my-updater")
	if err != nil {
		t.Errorf("Failed to create updater: %v", err)
	}
	if !osutils.FileExists(filepath.Join(silverDir, "backup-"+filepath.Base(file.Name()))) {
		t.Errorf("Expected silver config file to be backed up")
	}

	if err = updaterConf.DisableAutoUpdate(); err != nil {
		t.Errorf("Failed to disable update: %v", err)
	}

	if enabled, err := updaterConf.IsAutoUpdateEnabled(); err != nil {
		t.Errorf("Failed to check if update is enabled: %v", err)
	} else if enabled {
		t.Errorf("Expected update to be disabled")
	}

	if conf, err := config.LoadConfigNoReplacements(file.Name()); err != nil {
		t.Errorf("Failed to load updated config: %v", err)
	} else if len(conf.StartupTasks) > 0 {
		t.Errorf("Expected all updated tasks to be removed")
	}
	_ = os.Remove(filepath.Join(silverDir, config.ReloadFileName))

	if err = updaterConf.EnableAutoUpdates(); err != nil {
		t.Errorf("Failed to enable update: %v", err)
	}

	if enabled, err := updaterConf.IsAutoUpdateEnabled(); err != nil {
		t.Errorf("Failed to check if update is enabled: %v", err)
	} else if !enabled {
		t.Errorf("Expected update to be enabled")
	}
}

func TestConfWithoutUpdates(t *testing.T) {
	str := `{
	"ServiceDescription": {
        "DisplayName": "The Simple Service",
        "Description": "Simple service without update"
    },
    "Services": [
        {
            "Path": "simple-server.exe"
        }
    ],
	"StartupTasks": [
        {
            "Path": "not-updater.exe",
            "Args": ["foo"]
        }
	]
}`
	file, err := createConf(t, str)
	if err != nil {
		t.Errorf("Failed to create conf file: %v", err)
	}
	defer func() { _ = os.Remove(file.Name()) }()

	silverDir := filepath.Dir(file.Name())
	updaterConf, err := updaterconf.Create(silverDir, file.Name(), "my-updater")
	if err != nil {
		t.Errorf("Failed to create updater: %v", err)
	}

	if enabled, err := updaterConf.IsAutoUpdateEnabled(); err != nil {
		t.Errorf("Failed to check if update is enabled: %v", err)
	} else if enabled {
		t.Errorf("Expected update to be disabled")
	}

	if err = updaterConf.DisableAutoUpdate(); err != nil {
		t.Errorf("Failed to disable update: %v", err)
	}

	if conf, err := config.LoadConfigNoReplacements(file.Name()); err != nil {
		t.Errorf("Failed to load updated config: %v", err)
	} else if len(conf.StartupTasks) != 1 {
		t.Errorf("Expected all updated tasks to be left")
	}
}

// createConf writes data to a config file in a fresh directory per test, so
// files the updater writes beside it (.reload, backups) don't leak between tests.
func createConf(t *testing.T, data string) (*os.File, error) {
	t.Helper()
	file, err := ioutil.TempFile(t.TempDir(), "test-silver-config")
	if err != nil {
		return nil, err
	}
	// Callers only use the name. Close now, as Windows can't remove the TempDir while it's open.
	if err = file.Close(); err != nil {
		return nil, err
	}
	err = osutils.WriteFileString(file.Name(), data, 0600)
	if err != nil {
		return nil, err
	}
	return file, err
}

func TestCreateArgs(t *testing.T) {
	file, err := createConf(t, `{"ServiceDescription": {"DisplayName": "The Simple Service"`)
	if err != nil {
		t.Errorf("Failed to create conf file: %v", err)
	}
	defer func() { _ = os.Remove(file.Name()) }()

	type args struct {
		silverDir            string
		silverConfigFilename string
		updaterFilename      string
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "Test updater create invalid args",
			args: args{
				silverDir:            "xyz",
				silverConfigFilename: "not-found",
				updaterFilename:      "foobar",
			},
			wantErr: true,
		},
		{
			name: "Test updater create invalid empty dir",
			args: args{
				silverDir:            "",
				silverConfigFilename: "not-found",
			},
			wantErr: true,
		},
		{
			name: "Test updater create invalid empty conf",
			args: args{
				silverDir: ".",
			},
			wantErr: true,
		},
		{
			name: "Test updater create with valid args",
			args: args{
				silverDir:            filepath.Dir(file.Name()),
				silverConfigFilename: filepath.Base(file.Name()),
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := updaterconf.Create(tt.args.silverDir, tt.args.silverConfigFilename, tt.args.updaterFilename)
			if (err != nil) != tt.wantErr {
				t.Errorf("Create() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && got == nil {
				t.Errorf("Create expected to return non nil")
			}
		})
	}
}

// --- reload file ---------------------------------------------------------------

// reloadFixture creates a silver dir holding an auto-update-enabled config.
func reloadFixture(t *testing.T) (silverDir, confPath, reloadPath string) {
	t.Helper()
	silverDir = t.TempDir()
	confPath = filepath.Join(silverDir, "silver.conf")
	conf := `{
	"ServiceDescription": {"DisplayName": "Reload Service"},
	"Services": [{"Path": "simple-server.exe"}],
	"StartupTasks": [{"Path": "my-updater.exe", "Args": ["https://example.invalid/check"]}]
}`
	if err := osutils.WriteFileString(confPath, conf, 0600); err != nil {
		t.Fatal(err)
	}
	return silverDir, confPath, filepath.Join(silverDir, config.ReloadFileName)
}

// writeReload writes an empty .reload whose mtime is now minus age
// (a negative age gives a future mtime).
func writeReload(t *testing.T, path string, age time.Duration) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0644); err != nil {
		t.Fatal(err)
	}
	mt := time.Now().Add(-age)
	if err := os.Chtimes(path, mt, mt); err != nil {
		t.Fatal(err)
	}
}

// Create never deletes .reload, whatever its age: a consuming service that
// hasn't handled it yet must still reload, and observing services may not
// have seen it yet.
func TestCreate_KeepsReloadFile(t *testing.T) {
	cases := []struct {
		name string
		age  time.Duration
	}{
		{name: "just written", age: 0},
		{name: "left over from an earlier update", age: time.Hour},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, conf, reload := reloadFixture(t)
			writeReload(t, reload, tc.age)
			if _, err := updaterconf.Create(dir, conf, "my-updater"); err != nil {
				t.Fatalf("Create() = %v", err)
			}
			if !osutils.FileExists(reload) {
				t.Error(".reload removed by Create(), want it kept")
			}
		})
	}
}

// Toggling auto-update while an earlier reload is still pending must apply the
// change and leave a pending reload, so the services reload with the final config.
func TestToggleAutoUpdates_WhileReloadPending(t *testing.T) {
	dir, conf, reload := reloadFixture(t)
	writeReload(t, reload, 0)
	u, err := updaterconf.Create(dir, conf, "my-updater")
	if err != nil {
		t.Fatalf("Create() = %v", err)
	}

	steps := []struct {
		name        string
		toggle      func() error
		wantEnabled bool
	}{
		{"disable", u.DisableAutoUpdate, false},
		{"enable", u.EnableAutoUpdates, true},
		{"disable again", u.DisableAutoUpdate, false},
	}
	for _, s := range steps {
		if !u.IsReloading() {
			t.Fatalf("%s: precondition: IsReloading() = false, want a pending reload", s.name)
		}
		if err := s.toggle(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if got, err := u.IsAutoUpdateEnabled(); err != nil {
			t.Fatalf("%s: IsAutoUpdateEnabled() = %v", s.name, err)
		} else if got != s.wantEnabled {
			t.Errorf("%s: IsAutoUpdateEnabled() = %v, want %v", s.name, got, s.wantEnabled)
		}
	}
	if !u.IsReloading() {
		t.Error("IsReloading() = false after toggles, want a pending reload")
	}
}

// With a .reload left over from an earlier update, toggling auto-update must
// still work and must signal a new reload by refreshing the file's mtime, so
// observing services see it.
func TestToggleAutoUpdates_WithLeftoverReload(t *testing.T) {
	dir, conf, reload := reloadFixture(t)
	writeReload(t, reload, time.Hour)
	u, err := updaterconf.Create(dir, conf, "my-updater")
	if err != nil {
		t.Fatalf("Create() = %v", err)
	}
	steps := []struct {
		name   string
		toggle func() error
	}{
		{"disable", u.DisableAutoUpdate},
		{"enable", u.EnableAutoUpdates},
	}
	for _, s := range steps {
		// Age the file again so each step starts from a leftover .reload.
		old := time.Now().Add(-time.Hour)
		writeReload(t, reload, time.Hour)
		if err := s.toggle(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		info, err := os.Stat(reload)
		if err != nil {
			t.Fatalf("%s: .reload missing after toggle: %v", s.name, err)
		}
		if !info.ModTime().After(old.Add(time.Minute)) {
			t.Errorf("%s: .reload mtime = %v, want it refreshed to about now", s.name, info.ModTime())
		}
		if !u.IsReloading() {
			t.Errorf("%s: IsReloading() = false right after toggle, want true", s.name)
		}
	}
}
