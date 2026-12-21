// SILVER - Service Wrapper
//
// Copyright (c) 2014-2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.

package config

import (
	"encoding/json"
	"testing"
)

func TestJSONEscapeString(t *testing.T) {
	tests := []struct {
		name, in string
	}{
		{"empty", ""},
		{"plain", "my-service"},
		{"windows path", `C:\Program Files\My Service`},
		{"trailing backslash", `C:\Users\bob\AppData\Local\`},
		{"quotes", `say "hi"`},
		{"ends with quote", `abc"`},
		{"control characters", "nul\x00 newline\n tab\t unit-sep\x1f"},
		{"html characters", "<a&b>"},
		{"line separators", "\u2028\u2029"},
		{"non-ascii", "café 日本"},
		{"variable token", "${ServiceName}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := jsonEscapeString(tt.in)

			var decoded string
			if err := json.Unmarshal([]byte(`"`+got+`"`), &decoded); err != nil {
				t.Fatalf("jsonEscapeString(%q) = %q, not valid inside a JSON string: %v", tt.in, got, err)
			}
			if decoded != tt.in {
				t.Errorf("jsonEscapeString(%q) = %q, decodes to %q", tt.in, got, decoded)
			}
		})
	}
}
