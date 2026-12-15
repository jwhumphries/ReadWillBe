package main

import (
	"github.com/spf13/cobra"
)

// newRootCmd builds the command tree. The server runs when no subcommand is
// given.
func newRootCmd() *cobra.Command {
	var cfgFile string
	cmd := &cobra.Command{
		Use:   "readwillbe",
		Short: "ReadWillBe - A daily reading plan tracker",
		Long: `ReadWillBe is a GOTH stack application that helps users track
progress through daily reading plans with support for CSV uploads
and manual plan creation.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runServer(cmd, cfgFile)
		},
	}

	cmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is ./readwillbe.yaml)")
	cmd.PersistentFlags().String("port", "", "port to listen on (default is 8080)")
	cmd.PersistentFlags().String("log-level", "", "log level (debug, info, warn, error)")

	cmd.AddCommand(newConfigCmd(&cfgFile), newUserCmd(&cfgFile), newVersionCmd())
	return cmd
}
