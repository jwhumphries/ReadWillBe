//go:build !dev

package main

import (
	"log/slog"

	"github.com/spf13/afero"
	"gorm.io/gorm"
)

func seedDatabase(_ *slog.Logger, _ *gorm.DB, _ afero.Fs) error {
	return nil
}
