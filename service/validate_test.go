package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	skipped := []error{errors.New(`include "a.conf" skipped: bad`)}
	const valid = "Config is valid\n"

	for _, tc := range []struct {
		name       string
		cmdLine    []string
		skipped    []error
		wantCode   int
		wantStdout string
		wantStderr string // substring; "" means nothing is written
	}{
		{name: "all includes loaded", cmdLine: []string{"validate"}, wantStdout: valid},
		{name: "skipped include is valid by default", cmdLine: []string{"validate"}, skipped: skipped, wantStdout: valid},
		{name: "strict, all includes loaded", cmdLine: []string{"validate", "--strict"}, wantStdout: valid},
		{name: "strict, skipped include", cmdLine: []string{"validate", "--strict"}, skipped: skipped, wantCode: 1, wantStderr: "1 include(s) could not be loaded"},
		{name: "strict, single dash", cmdLine: []string{"validate", "-strict"}, skipped: skipped, wantCode: 1, wantStderr: "1 include(s) could not be loaded"},
		{name: "mistyped option", cmdLine: []string{"validate", "--stric"}, wantCode: 1, wantStderr: "-stric\n"},
		{name: "strict without dashes", cmdLine: []string{"validate", "strict"}, wantCode: 1, wantStderr: "'strict'"},
		{name: "help", cmdLine: []string{"validate", "-h"}, wantStderr: "-strict"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			action, args, err := parse(append([]string{"silver"}, tc.cmdLine...))
			if err != nil || action != "validate" {
				t.Fatalf("parse(%q) = %q, %v, want the validate action", tc.cmdLine, action, err)
			}
			var stdout, stderr bytes.Buffer
			if got := validate(args, tc.skipped, &stdout, &stderr); got != tc.wantCode {
				t.Errorf("exit code = %d, want %d", got, tc.wantCode)
			}
			if got := stdout.String(); got != tc.wantStdout {
				t.Errorf("stdout = %q, want %q", got, tc.wantStdout)
			}
			got := stderr.String()
			if !strings.Contains(got, tc.wantStderr) || (tc.wantStderr == "" && got != "") {
				t.Errorf("stderr = %q, want %q", got, tc.wantStderr)
			}
		})
	}
}
