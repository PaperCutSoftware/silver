package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// FuzzMergeIncludes checks that no include content can crash Silver or cost it the
// main config. The seeds run on every `go test`. To search for new failing inputs:
//
//	go test ./service/config -run '^$' -fuzz FuzzMergeIncludes -fuzztime 20s
func FuzzMergeIncludes(f *testing.F) {
	for _, seed := range []string{
		"",
		"null",
		"{}",
		"[]",
		`{"Services": [`,
		`{"Services": [null]}`,
		`{"Services": [{"Path": "a"}], "EnvironmentVars": {"A": "a"}}`,
		`{"Commands": [{"Path": "${UserDataRoot}/a"}]}`,
	} {
		f.Add([]byte(seed))
	}

	path := filepath.Join(f.TempDir(), "include.conf")
	f.Fuzz(func(t *testing.T, content []byte) {
		if err := os.WriteFile(path, content, 0600); err != nil {
			t.Fatal(err)
		}
		mainConf := Config{
			Services:        []Service{{command: command{Path: "main"}}},
			EnvironmentVars: map[string]string{"MAIN": "main"},
		}

		merged, skipped := MergeIncludes(mainConf, []string{path}, ReplacementVars{})

		if len(merged.Services) == 0 || !reflect.DeepEqual(merged.Services[0], mainConf.Services[0]) {
			t.Errorf("main service lost: %+v", merged.Services)
		}
		if len(skipped) > 0 && !reflect.DeepEqual(*merged, mainConf) {
			t.Errorf("skipped include changed the config: got %+v, want %+v", *merged, mainConf)
		}
	})
}
