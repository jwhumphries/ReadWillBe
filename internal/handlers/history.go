package handlers

import (
	"fmt"
	"net/http"

	mw "readwillbe/internal/middleware"
	"readwillbe/internal/views"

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

	return render(c, 200, views.History(a.Config, &user, readings))
}
