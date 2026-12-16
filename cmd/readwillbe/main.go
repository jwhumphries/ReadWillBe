// Package main is the entry point for the readwillbe HTTP server and CLI.
package main

import (
	"fmt"
	"os"

	// The release image has no zoneinfo; TZ and the tz setting need it.
	_ "time/tzdata"

	"github.com/spf13/afero"
)

func main() {
	if err := newRootCmd(afero.NewOsFs()).Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
