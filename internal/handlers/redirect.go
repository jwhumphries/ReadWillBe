package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// mutationRedirect ends a successful mutation: HX-Location for htmx, else 303.
func mutationRedirect(c *echo.Context, url string) error {
	if c.Request().Header.Get("HX-Request") == "true" {
		c.Response().Header().Set("HX-Location", url)
		return c.NoContent(http.StatusOK)
	}
	return c.Redirect(http.StatusSeeOther, url)
}
