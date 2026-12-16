package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/afero"
	"github.com/spf13/cobra"

	"github.com/jwhumphries/readwillbe/internal/config"
)

func newConfigCmd(fsys afero.Fs, cfgFile *string) *cobra.Command {
	return &cobra.Command{
		Use:   "config",
		Short: "Validate and display the current configuration",
		Long:  `Shows the merged configuration from defaults, config file, environment variables, and flags.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Read(fsys, *cfgFile, cmd.Flags())
			if err != nil {
				return err
			}

			var out strings.Builder
			fmt.Fprintln(&out, "Current Configuration:")
			fmt.Fprintln(&out, "======================")

			if cfg.File != "" {
				fmt.Fprintf(&out, "Config file: %s\n", cfg.File)
			} else {
				fmt.Fprintln(&out, "Config file: none (using defaults and environment variables)")
			}

			fmt.Fprintln(&out)
			fmt.Fprintf(&out, "  port:         %s\n", cfg.Port)
			fmt.Fprintf(&out, "  log_level:    %s\n", cfg.LogLevel)
			fmt.Fprintf(&out, "  db_path:      %s\n", cfg.DBPath)
			fmt.Fprintf(&out, "  allow_signup: %t\n", cfg.AllowSignup)
			fmt.Fprintf(&out, "  seed_db:      %t\n", cfg.SeedDB)

			if cfg.TZ != "" {
				fmt.Fprintf(&out, "  tz:           %s\n", cfg.TZ)
			}
			_, err = io.WriteString(cmd.OutOrStdout(), out.String())
			return err
		},
	}
}
