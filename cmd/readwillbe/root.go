package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	cfgFile  string
	port     string
	logLevel string
)

var rootCmd = &cobra.Command{
	Use:   "readwillbe",
	Short: "ReadWillBe - A daily reading plan tracker",
	Long: `ReadWillBe is a GOTH stack application that helps users track
progress through daily reading plans with support for CSV uploads
and manual plan creation.`,
	RunE: runServer,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is ./readwillbe.yaml)")
	rootCmd.PersistentFlags().StringVar(&port, "port", "", "port to listen on (default is 8080)")
	rootCmd.PersistentFlags().StringVar(&logLevel, "log-level", "", "log level (debug, info, warn, error)")
}
