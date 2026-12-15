package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"readwillbe/internal/config"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Validate and display the current configuration",
	Long:  `Shows the merged configuration from defaults, config file, environment variables, and flags.`,
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := config.Read(cfgFile, cmd.Flags())
		if err != nil {
			return err
		}

		fmt.Println("Current Configuration:")
		fmt.Println("======================")

		if cfg.File != "" {
			fmt.Printf("Config file: %s\n", cfg.File)
		} else {
			fmt.Println("Config file: none (using defaults and environment variables)")
		}

		fmt.Println()
		fmt.Printf("  port:         %s\n", cfg.Port)
		fmt.Printf("  log_level:    %s\n", cfg.LogLevel)
		fmt.Printf("  db_path:      %s\n", cfg.DBPath)
		fmt.Printf("  allow_signup: %t\n", cfg.AllowSignup)
		fmt.Printf("  seed_db:      %t\n", cfg.SeedDB)

		if cfg.TZ != "" {
			fmt.Printf("  tz:           %s\n", cfg.TZ)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(configCmd)
}
