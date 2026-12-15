package handlers

import (
	"log/slog"

	"github.com/spf13/afero"
	"gorm.io/gorm"

	"readwillbe/internal/auth"
	"readwillbe/internal/cache"
	"readwillbe/internal/config"
)

// API holds the dependencies shared by the handlers. Build it as a literal.
type API struct {
	Logger    *slog.Logger
	Config    config.Config
	DB        *gorm.DB
	FS        afero.Fs
	UserCache *cache.UserCache
	Hasher    *auth.Hasher
}
