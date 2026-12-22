// SILVER - Service Wrapper
//
// Copyright (c) 2026 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

// validate reports whether the loaded config is acceptable and returns the exit code.
//
// Not guaranteed to mean that the config will work nominally, as not all variables
// are resolved at this time.
//
// This function is lenient by default. Skipped `Include` directives are not considered
// errors, unless the "--strict" flag is added.
func validate(args []string, skippedIncludes []error, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	strict := flags.Bool("strict", false, "Fail if an include can't be loaded")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "ERROR: Unexpected validate argument '%s'\n", flags.Arg(0))
		return 1
	}
	if *strict && len(skippedIncludes) > 0 {
		_, _ = fmt.Fprintf(stderr, "ERROR: Invalid config - %d include(s) could not be loaded\n", len(skippedIncludes))
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "Config is valid")
	return 0
}
