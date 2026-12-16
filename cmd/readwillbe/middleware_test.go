package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func TestGzipConfiguration(t *testing.T) {
	e := echo.New()

	gzipConfig := middleware.GzipConfig{
		Level:     5,
		MinLength: 1400,
		Skipper:   middleware.DefaultSkipper,
	}
	e.Use(middleware.GzipWithConfig(gzipConfig))

	e.GET("/short", func(c *echo.Context) error {
		return c.String(http.StatusOK, "short response")
	})

	e.GET("/long", func(c *echo.Context) error {
		return c.String(http.StatusOK, strings.Repeat("a", 1500))
	})

	t.Run("Short response should not be compressed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/short", nil)
		req.Header.Set(echo.HeaderAcceptEncoding, "gzip")
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if got := rec.Body.String(); got != "short response" {
			t.Errorf("body = %q, want %q", got, "short response")
		}
		if got := rec.Header().Get(echo.HeaderContentEncoding); got != "" {
			t.Errorf("Content-Encoding = %q, want empty", got)
		}
	})

	t.Run("Long response should be compressed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/long", nil)
		req.Header.Set(echo.HeaderAcceptEncoding, "gzip")
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get(echo.HeaderContentEncoding); got != "gzip" {
			t.Errorf("Content-Encoding = %q, want %q", got, "gzip")
		}
		if n := rec.Body.Len(); n <= 0 || n >= 1500 {
			t.Errorf("compressed body length = %d, want between 1 and 1499", n)
		}
	})
}
