package handlers

import (
	"log/slog"

	"github.com/a-h/templ"
	"github.com/spf13/afero"

	"github.com/jwhumphries/readwillbe/internal/auth"
	"github.com/jwhumphries/readwillbe/internal/cache"
	"github.com/jwhumphries/readwillbe/internal/config"
	"github.com/jwhumphries/readwillbe/internal/repository"
	"github.com/jwhumphries/readwillbe/internal/views"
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
	// Assets renders the script and stylesheet tags of every page.
	Assets templ.Component
}

// page is the data every full page needs.
func (a *API) page() views.Page {
	return views.Page{Config: a.Config, Assets: a.Assets}
}
