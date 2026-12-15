// Package main is the entry point for the readwillbe HTTP server and CLI.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/afero"
)

const UserKey = "session-user"

func main() {
	if err := newRootCmd(afero.NewOsFs()).Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
