//go:build !dev

package main

import (
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// staticCacheMiddleware leaves static assets cacheable in release builds.
func staticCacheMiddleware() echo.MiddlewareFunc { return nil }

// compressionMiddleware gzips responses in release builds.
func compressionMiddleware() echo.MiddlewareFunc {
	return middleware.GzipWithConfig(middleware.GzipConfig{
		Level:     5,
		MinLength: 1400,
		Skipper:   middleware.DefaultSkipper,
	})
}
