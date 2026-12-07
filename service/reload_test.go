package main

import (
	"testing"

	"github.com/papercutsoftware/silver/service/config"
	"github.com/papercutsoftware/silver/service/reloadfile"
)

func TestIsAllUsersService_FalseForEveryConfig(t *testing.T) {
	cases := []struct {
		name string
		conf func(t *testing.T) *config.Config
	}{
		{"zero value", func(t *testing.T) *config.Config { return &config.Config{} }},
		{"logging-defaultdateformat.conf", func(t *testing.T) *config.Config {
			return loadTestConfig(t, "logging-defaultdateformat.conf")
		}},
		{"logging-with-microseconds.conf", func(t *testing.T) *config.Config {
			return loadTestConfig(t, "logging-with-microseconds.conf")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isAllUsersService(tc.conf(t)); got {
				t.Fatalf("isAllUsersService() = true, want false")
			}
		})
	}
}

func TestReloadModeFor_ConsumeUntilAllUsersIsConfigurable(t *testing.T) {
	if got := reloadModeFor(&config.Config{}); got != reloadfile.Consume {
		t.Fatalf("reloadModeFor() = %v, want %v", got, reloadfile.Consume)
	}
}
