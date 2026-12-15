package handlers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"
)

var errTemplate = errors.New("template exploded")

func newRenderTestServer() (*echo.Echo, *logRecorder) {
	logger, hook := newLogRecorder()
	e := echo.New()
	e.HTTPErrorHandler = (&API{Logger: logger}).ErrorHandler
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

	assertStatus(t, rec, http.StatusInternalServerError)
	if strings.Contains(rec.Body.String(), "partial page") {
		t.Errorf("body = %q, want no partial page", rec.Body.String())
	}
	requireEntries(t, hook, 1)
	if got := hook.LastEntry().Level; got != slog.LevelError {
		t.Errorf("level = %v, want %v", got, slog.LevelError)
	}
	if err := loggedError(t, hook.LastEntry()); !errors.Is(err, errTemplate) {
		t.Errorf("logged error = %v, want errTemplate", err)
	}
}

func TestRenderWritesStatusAndBody(t *testing.T) {
	e, hook := newRenderTestServer()

	rec := serveWithHeaders(e, http.MethodGet, "/invalid", nil)

	assertStatus(t, rec, http.StatusUnprocessableEntity)
	if got := rec.Body.String(); got != "<p>title is required</p>" {
		t.Errorf("body = %q, want %q", got, "<p>title is required</p>")
	}
	if ct := rec.Header().Get(echo.HeaderContentType); !strings.Contains(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	assertNoEntries(t, hook)
}
