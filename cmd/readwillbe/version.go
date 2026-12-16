package main

import (
	"fmt"

	"github.com/jwhumphries/readwillbe/version"

	"github.com/spf13/cobra"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version number of ReadWillBe",
		Long:  `All software has versions. This is ReadWillBe's`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "ReadWillBe %s\n", version.Version)
			return err
		},
	}
}
