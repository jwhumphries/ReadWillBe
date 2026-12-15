package handlers

import (
	"log/slog"

	"github.com/spf13/afero"

	"readwillbe/internal/auth"
	"readwillbe/internal/cache"
	"readwillbe/internal/config"
	"readwillbe/internal/repository"
)

// API holds the dependencies shared by the handlers. Build it as a literal.
type API struct {
	Logger    *slog.Logger
	Config    config.Config
	Repo      *repository.Repo
	FS        afero.Fs
	UserCache *cache.UserCache
	Hasher    *auth.Hasher
	// Jobs runs work that outlives a request, such as CSV imports.
	Jobs *Jobs
}
