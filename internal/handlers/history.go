package handlers

import (
	"fmt"
	"net/http"

	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/views"

	"github.com/labstack/echo/v5"
)

// HistoryHandler renders the user's completed readings, newest first.
func (a *API) HistoryHandler(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	readings, err := a.Repo.CompletedReadings(c.Request().Context(), user.ID)
	if err != nil {
		return fmt.Errorf("loading history: %w", err)
	}

	return render(c, 200, views.HistoryPage(a.page(), &user, readings))
}
