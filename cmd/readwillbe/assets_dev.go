//go:build dev

package main

import (
	"strings"

	"github.com/labstack/echo/v5"
)

// staticCacheMiddleware stops the browser caching static assets in dev builds,
// so rebuilt CSS and JS show up on reload.
func staticCacheMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if strings.HasPrefix(c.Request().URL.Path, "/static/") {
				c.Response().Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
				c.Response().Header().Set("Pragma", "no-cache")
				c.Response().Header().Set("Expires", "0")
			}
			return next(c)
		}
	}
}

// compressionMiddleware is off in dev builds.
func compressionMiddleware() echo.MiddlewareFunc { return nil }
