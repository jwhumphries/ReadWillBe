package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/spf13/afero"
	"github.com/spf13/cobra"

	"github.com/jwhumphries/readwillbe/internal/auth"
	"github.com/jwhumphries/readwillbe/internal/config"
	"github.com/jwhumphries/readwillbe/internal/handlers"
	"github.com/jwhumphries/readwillbe/internal/repository"
)

func newUserCmd(fsys afero.Fs, cfgFile *string) *cobra.Command {
	setPasswordCmd := &cobra.Command{
		Use:   "set-password <email>",
		Short: "Set a user's password, reading it from stdin",
		Long: `Sets the password of an existing user to the first line read from stdin
and signs that user out everywhere. For example:

  printf '%s\n' "$NEW_PASSWORD" | readwillbe user set-password me@example.com`,
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Read(fsys, *cfgFile, cmd.Flags())
			if err != nil {
				return err
			}
			logger := slog.New(slog.NewJSONHandler(cmd.ErrOrStderr(), &slog.HandlerOptions{Level: cfg.Level()}))
			repo, err := repository.Open(cfg.DBPath, logger)
			if err != nil {
				return fmt.Errorf("opening database: %w", err)
			}
			defer func() { _ = repo.Close() }()
			if err := setPassword(cmd.Context(), repo, auth.NewDefaultHasher(), args[0], cmd.InOrStdin()); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Password updated for %s\n", args[0])
			return err
		},
	}

	userCmd := &cobra.Command{
		Use:   "user",
		Short: "Manage user accounts",
	}
	userCmd.AddCommand(setPasswordCmd)
	return userCmd
}

// setPassword replaces the password of the user with email by the first line
// of in, and deletes that user's sessions.
func setPassword(ctx context.Context, repo *repository.Repo, hasher *auth.Hasher, email string, in io.Reader) error {
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("reading password from stdin: %w", err)
	}
	password := strings.TrimRight(line, "\r\n")
	if len(password) < handlers.MinPasswordLength || len(password) > handlers.MaxPasswordLength {
		return fmt.Errorf("password must be between %d and %d characters", handlers.MinPasswordLength, handlers.MaxPasswordLength)
	}

	user, err := repo.UserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("no user with email %s", email)
		}
		return fmt.Errorf("finding user: %w", err)
	}

	hash, err := hasher.Hash(password)
	if err != nil {
		return err
	}

	if err := repo.ResetPassword(ctx, user.ID, hash); err != nil {
		return fmt.Errorf("resetting password: %w", err)
	}
	return nil
}
