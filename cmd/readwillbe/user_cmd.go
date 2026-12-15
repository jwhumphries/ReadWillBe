package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/spf13/afero"
	"github.com/spf13/cobra"
	"gorm.io/gorm"

	"readwillbe/internal/auth"
	"readwillbe/internal/config"
	"readwillbe/internal/handlers"
	"readwillbe/internal/repository"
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
			db, err := gorm.Open(sqlite.Open(cfg.DBPath), &gorm.Config{})
			if err != nil {
				return fmt.Errorf("opening database: %w", err)
			}
			if err := migrateDB(db); err != nil {
				return fmt.Errorf("migrating database: %w", err)
			}
			if err := setPassword(db, auth.NewDefaultHasher(), args[0], cmd.InOrStdin()); err != nil {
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
func setPassword(db *gorm.DB, hasher *auth.Hasher, email string, in io.Reader) error {
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("reading password from stdin: %w", err)
	}
	password := strings.TrimRight(line, "\r\n")
	if len(password) < handlers.MinPasswordLength || len(password) > handlers.MaxPasswordLength {
		return fmt.Errorf("password must be between %d and %d characters", handlers.MinPasswordLength, handlers.MaxPasswordLength)
	}

	user, err := repository.GetUserByEmail(db, email)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("no user with email %s", email)
		}
		return fmt.Errorf("finding user: %w", err)
	}

	hash, err := hasher.Hash(password)
	if err != nil {
		return err
	}

	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&user).Update("password", hash).Error; err != nil {
			return fmt.Errorf("updating password: %w", err)
		}
		if err := repository.DeleteUserSessions(tx, user.ID); err != nil {
			return fmt.Errorf("deleting sessions: %w", err)
		}
		return nil
	})
}
