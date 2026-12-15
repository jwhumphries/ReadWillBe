package handlers

import (
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	mw "readwillbe/internal/middleware"
	"readwillbe/internal/repository"
	"readwillbe/internal/views"
)

// NotificationCount renders the notification bell with the active reading count.
func (a *API) NotificationCount(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.NoContent(http.StatusUnauthorized)
	}

	count, err := repository.GetActiveReadingsCount(a.Repo.DB().WithContext(c.Request().Context()), user.ID)
	if err != nil {
		// Log error but return 0 count
		return render(c, 200, views.NotificationBell(0))
	}

	return render(c, 200, views.NotificationBell(int(count)))
}

// NotificationDropdown renders the notification dropdown of active readings.
func (a *API) NotificationDropdown(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.NoContent(http.StatusUnauthorized)
	}

	readings, err := repository.GetActiveReadings(a.Repo.DB().WithContext(c.Request().Context()), user.ID, 5)
	if err != nil {
		return fmt.Errorf("loading notifications: %w", err)
	}

	return render(c, 200, views.NotificationDropdown(readings))
}

// JSON API handlers for React components

// APINotificationCount returns the active reading count as JSON.
func (a *API) APINotificationCount(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
	}

	count, err := repository.GetActiveReadingsCount(a.Repo.DB().WithContext(c.Request().Context()), user.ID)
	if err != nil {
		return c.JSON(http.StatusOK, map[string]int{"count": 0})
	}

	return c.JSON(http.StatusOK, map[string]int64{"count": count})
}

type apiReading struct {
	ID      uint     `json:"id"`
	Date    string   `json:"date"`
	Content string   `json:"content"`
	Plan    *apiPlan `json:"plan,omitempty"`
}

type apiPlan struct {
	ID    uint   `json:"id"`
	Title string `json:"title"`
}

// APINotificationReadings returns the active readings as JSON.
func (a *API) APINotificationReadings(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
	}

	readings, err := repository.GetActiveReadings(a.Repo.DB().WithContext(c.Request().Context()), user.ID, 10)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to fetch readings").Wrap(err)
	}

	apiReadings := make([]apiReading, len(readings))
	for i, r := range readings {
		apiReadings[i] = apiReading{
			ID:      r.ID,
			Date:    r.FormattedDate(),
			Content: r.Content,
		}
		if r.Plan.ID != 0 {
			apiReadings[i].Plan = &apiPlan{
				ID:    r.Plan.ID,
				Title: r.Plan.Title,
			}
		}
	}

	return c.JSON(http.StatusOK, map[string][]apiReading{"readings": apiReadings})
}
