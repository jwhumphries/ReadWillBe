package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errTemplate = errors.New("template exploded")

func newRenderTestServer() (*echo.Echo, *logtest.Hook) {
	logger, hook := logtest.NewNullLogger()
	e := echo.New()
	e.HTTPErrorHandler = errorHandler(logger)
	e.GET("/broken", func(c *echo.Context) error {
		return render(c, http.StatusOK, templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
			_, _ = io.WriteString(w, "<p>partial page")
			return errTemplate
		}))
	})
	e.GET("/invalid", func(c *echo.Context) error {
		return render(c, http.StatusUnprocessableEntity, templ.Raw("<p>title is required</p>"))
	})
	return e, hook
}

func TestRenderFailureIsCleanServerError(t *testing.T) {
	e, hook := newRenderTestServer()

	rec := serveWithHeaders(e, http.MethodGet, "/broken", nil)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "partial page")
	require.Len(t, hook.AllEntries(), 1)
	assert.Equal(t, logrus.ErrorLevel, hook.LastEntry().Level)
	assert.ErrorIs(t, hook.LastEntry().Data[logrus.ErrorKey].(error), errTemplate)
}

func TestRenderWritesStatusAndBody(t *testing.T) {
	e, hook := newRenderTestServer()

	rec := serveWithHeaders(e, http.MethodGet, "/invalid", nil)

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Equal(t, "<p>title is required</p>", rec.Body.String())
	assert.Contains(t, rec.Header().Get(echo.HeaderContentType), "text/html")
	assert.Empty(t, hook.AllEntries())
}
