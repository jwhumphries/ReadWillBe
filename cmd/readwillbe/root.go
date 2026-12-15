package main

import (
	"github.com/spf13/afero"
	"github.com/spf13/cobra"
)

// newRootCmd builds the command tree, doing all file I/O through fsys. The
// server runs when no subcommand is given.
func newRootCmd(fsys afero.Fs) *cobra.Command {
	var cfgFile string
	cmd := &cobra.Command{
		Use:   "readwillbe",
		Short: "ReadWillBe - A daily reading plan tracker",
		Long: `ReadWillBe is a GOTH stack application that helps users track
progress through daily reading plans with support for CSV uploads
and manual plan creation.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runServer(cmd, fsys, cfgFile)
		},
	}

	cmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is ./readwillbe.yaml)")
	cmd.PersistentFlags().String("port", "", "port to listen on (default is 8080)")
	cmd.PersistentFlags().String("log-level", "", "log level (debug, info, warn, error)")

	cmd.AddCommand(newConfigCmd(fsys, &cfgFile), newUserCmd(fsys, &cfgFile), newVersionCmd())
	return cmd
}
