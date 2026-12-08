package main

import (
	"testing"

	"github.com/papercutsoftware/silver/service/config"
	"github.com/papercutsoftware/silver/service/reloadfile"
)

func TestReloadModeFor_ByServiceLevel(t *testing.T) {
	cases := []struct {
		name         string
		conf         func(t *testing.T) *config.Config
		wantAllUsers bool
		wantMode     reloadfile.Mode
	}{
		{"zero value", func(t *testing.T) *config.Config { return &config.Config{} }, false, reloadfile.Consume},
		{"system", withServiceLevel("system"), false, reloadfile.Consume},
		{"user", withServiceLevel("user"), false, reloadfile.Consume},
		{"allusers", withServiceLevel("allusers"), true, reloadfile.Observe},
		{"legacy UserLevel", func(t *testing.T) *config.Config {
			c := &config.Config{}
			c.ServiceConfig.UserLevel = true
			return c
		}, false, reloadfile.Consume},
		{"logging-defaultdateformat.conf", func(t *testing.T) *config.Config {
			return loadTestConfig(t, "logging-defaultdateformat.conf")
		}, false, reloadfile.Consume},
		{"logging-with-microseconds.conf", func(t *testing.T) *config.Config {
			return loadTestConfig(t, "logging-with-microseconds.conf")
		}, false, reloadfile.Consume},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conf := tc.conf(t)
			if got := isAllUsersService(conf); got != tc.wantAllUsers {
				t.Errorf("isAllUsersService() = %v, want %v", got, tc.wantAllUsers)
			}
			if got := reloadModeFor(conf); got != tc.wantMode {
				t.Errorf("reloadModeFor() = %v, want %v", got, tc.wantMode)
			}
		})
	}
}

func withServiceLevel(level string) func(t *testing.T) *config.Config {
	return func(t *testing.T) *config.Config {
		c := &config.Config{}
		c.ServiceConfig.ServiceLevel = level
		return c
	}
}
