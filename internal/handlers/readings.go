package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/repository"
)

// MaxContentLength is defined in plans.go

// readingUpdateError maps a failed reading update to its response.
func readingUpdateError(err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return echo.NewHTTPError(http.StatusNotFound, "Reading not found")
	}
	return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update reading").Wrap(err)
}

// CompleteReading marks a reading completed.
func (a *API) CompleteReading(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid reading ID")
	}

	if err := a.Repo.CompleteReading(c.Request().Context(), user.ID, uint(id)); err != nil {
		return readingUpdateError(err)
	}

	return c.Redirect(http.StatusFound, "/dashboard")
}

// UncompleteReading marks a completed reading pending again.
func (a *API) UncompleteReading(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid reading ID")
	}

	if err := a.Repo.UncompleteReading(c.Request().Context(), user.ID, uint(id)); err != nil {
		return readingUpdateError(err)
	}

	return c.Redirect(http.StatusFound, "/history")
}

// UpdateReading changes a reading's content.
func (a *API) UpdateReading(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid reading ID")
	}

	content := c.FormValue("content")
	if content == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Content is required")
	}

	if len(content) > MaxContentLength {
		return echo.NewHTTPError(http.StatusBadRequest, "Content exceeds maximum length")
	}

	if err := a.Repo.UpdateReadingContent(c.Request().Context(), user.ID, uint(id), content); err != nil {
		return readingUpdateError(err)
	}

	return c.Redirect(http.StatusFound, "/plans")
}
