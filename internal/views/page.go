package views

import (
	"github.com/a-h/templ"

	"github.com/jwhumphries/readwillbe/internal/config"
)

// Page is the data every full page needs: the app config and the asset tags.
type Page struct {
	config.Config
	// Assets renders the script and stylesheet tags (internal/static); nil
	// renders none, which is what render tests want.
	Assets templ.Component
}
