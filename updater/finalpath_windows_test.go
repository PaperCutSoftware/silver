// SILVER - Service Wrapper
// Auto Updater
//
// Copyright (c) 2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.
//

package main

import "testing"

func TestStripExtendedPrefix(t *testing.T) {
	cases := []struct{ in, want string }{
		{`\\?\C:\Program Files\App`, `C:\Program Files\App`},
		{`\\?\UNC\server\share\dir`, `\\server\share\dir`},
		{`C:\already\plain`, `C:\already\plain`},
	}
	for _, tc := range cases {
		if got := stripExtendedPrefix(tc.in); got != tc.want {
			t.Errorf("stripExtendedPrefix(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
