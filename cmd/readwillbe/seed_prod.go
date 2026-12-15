//go:build !dev

package main

import (
	"context"
	"log/slog"

	"github.com/spf13/afero"

	"readwillbe/internal/repository"
)

func seedDatabase(_ context.Context, _ *slog.Logger, _ *repository.Repo, _ afero.Fs) error {
	return nil
}
