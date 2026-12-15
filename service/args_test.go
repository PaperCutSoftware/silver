package main

import (
	"testing"

	"github.com/kardianos/service"
)

func TestParse_AllUsersActions(t *testing.T) {
	for _, action := range []string{"startallusers", "stopallusers"} {
		got, _, err := parse([]string{"silver", action})
		if err != nil {
			t.Errorf("parse(%q) error: %v", action, err)
		}
		if got != action {
			t.Errorf("parse(%q) action = %q", action, got)
		}
	}
	// The library's names aren't Silver CLI actions.
	for _, action := range []string{"startall", "stopall"} {
		if _, _, err := parse([]string{"silver", action}); err == nil {
			t.Errorf("parse(%q) should fail", action)
		}
	}
}

func TestControlAction(t *testing.T) {
	tests := map[string]string{
		"startallusers": service.AllUsersControlAction[0],
		"stopallusers":  service.AllUsersControlAction[1],
		"start":         "start",
		"install":       "install",
	}
	for in, want := range tests {
		if got := controlAction(in); got != want {
			t.Errorf("controlAction(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsServiceRun(t *testing.T) {
	cases := map[string]struct {
		args []string
		want bool
	}{
		"no args":     {nil, true},
		"binary only": {[]string{"silver"}, true},
		"run":         {[]string{"silver", "run"}, true},
		"help":        {[]string{"silver", "help"}, false},
		"typo":        {[]string{"silver", "instal"}, false},
		"check alias": {[]string{"silver", "check"}, false},
	}
	for _, arg := range []string{"-run", "/run", "--run", "/install", "setup", "remove", "delete"} {
		cases[arg] = struct {
			args []string
			want bool
		}{[]string{"silver", arg}, false}
	}
	for _, action := range validArgs {
		if action == "run" {
			continue
		}
		cases[action] = struct {
			args []string
			want bool
		}{[]string{"silver", action, "x"}, false}
	}

	for name, tc := range cases {
		if got := isServiceRun(tc.args); got != tc.want {
			t.Errorf("%s: isServiceRun(%q) = %v, want %v", name, tc.args, got, tc.want)
		}
	}
}
