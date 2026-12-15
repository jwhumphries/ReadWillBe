// Package main is the entry point for the readwillbe HTTP server and CLI.
package main

import (
	"fmt"
	"os"
)

const UserKey = "session-user"

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
