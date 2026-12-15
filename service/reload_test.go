package main

import (
	"bytes"
	"errors"
	"log"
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

func TestReloadConf(t *testing.T) {
	previous := &config.Config{ServiceDescription: config.ServiceDescription{DisplayName: "previous"}}
	reloaded := &config.Config{ServiceDescription: config.ServiceDescription{DisplayName: "reloaded"}}
	cases := []struct {
		name      string
		skipped   []error
		err       error
		wantConf  *config.Config
		wantLog   string
		wantError string
	}{
		{name: "clean reload", wantConf: reloaded},
		{
			name:     "bad include",
			skipped:  []error{errors.New(`include "a.conf" skipped: bad`)},
			wantConf: reloaded,
			wantLog:  `WARNING: include "a.conf" skipped: bad` + "\n",
		},
		{
			name:      "bad main conf",
			err:       errors.New("unexpected end of JSON input"),
			wantConf:  previous,
			wantError: "ERROR: Reload failed, keeping the previous config: unexpected end of JSON input\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logBuf, errBuf bytes.Buffer
			ctx := &context{conf: previous, logger: log.New(&logBuf, "", 0), errorLogger: log.New(&errBuf, "", 0)}
			load := func() (*config.Config, []error, error) {
				if tc.err != nil {
					return nil, nil, tc.err
				}
				return reloaded, tc.skipped, nil
			}

			reloadConf(ctx, load)

			if ctx.conf != tc.wantConf {
				t.Errorf("conf = %v, want the %s conf", ctx.conf, tc.wantConf.ServiceDescription.DisplayName)
			}
			if logBuf.String() != tc.wantLog {
				t.Errorf("logger got %q, want %q", logBuf.String(), tc.wantLog)
			}
			if errBuf.String() != tc.wantError {
				t.Errorf("errorLogger got %q, want %q", errBuf.String(), tc.wantError)
			}
		})
	}
}
