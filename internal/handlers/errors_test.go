package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/repository"
)

var errBoom = errors.New("disk on fire")

type logEntry struct {
	Level slog.Level
	Attrs map[string]any
}

// logRecorder is a slog.Handler that keeps every record for assertions.
type logRecorder struct {
	mu      sync.Mutex
	entries []logEntry
}

func newLogRecorder() (*slog.Logger, *logRecorder) {
	r := &logRecorder{}
	return slog.New(r), r
}

func (r *logRecorder) Enabled(context.Context, slog.Level) bool { return true }

func (r *logRecorder) Handle(_ context.Context, rec slog.Record) error {
	attrs := map[string]any{}
	rec.Attrs(func(a slog.Attr) bool {
		attrs[a.Key] = a.Value.Any()
		return true
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, logEntry{Level: rec.Level, Attrs: attrs})
	return nil
}

func (r *logRecorder) WithAttrs([]slog.Attr) slog.Handler { return r }

func (r *logRecorder) WithGroup(string) slog.Handler { return r }

func (r *logRecorder) AllEntries() []logEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]logEntry(nil), r.entries...)
}

func (r *logRecorder) LastEntry() logEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.entries[len(r.entries)-1]
}

func newErrorTestServer(t *testing.T) (*echo.Echo, *logRecorder) {
	t.Helper()
	logger, hook := newLogRecorder()
	e := echo.New()
	e.HTTPErrorHandler = (&API{Logger: logger}).ErrorHandler
	fail := func(_ *echo.Context) error { return errBoom }
	bad := func(_ *echo.Context) error { return echo.NewHTTPError(http.StatusBadRequest, "title is required") }
	e.GET("/fail", fail)
	e.HEAD("/fail", fail)
	e.GET("/bad", bad)
	e.GET("/api/fail", fail)
	e.GET("/api/bad", bad)
	conflict := func(_ *echo.Context) error { return fmt.Errorf("saving row: %w", repository.ErrConflict) }
	e.GET("/conflict", conflict)
	e.GET("/api/conflict", conflict)
	return e, hook
}

func serveWithHeaders(e *echo.Echo, method, path string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestErrorHandlerLogsUnknownErrorWithCause(t *testing.T) {
	e, hook := newErrorTestServer(t)

	rec := serveWithHeaders(e, http.MethodGet, "/fail", nil)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Equal(t, "Internal Server Error", rec.Body.String())
	assert.NotContains(t, rec.Body.String(), "disk on fire")

	require.Len(t, hook.AllEntries(), 1)
	entry := hook.LastEntry()
	assert.Equal(t, slog.LevelError, entry.Level)
	assert.ErrorIs(t, entry.Attrs["error"].(error), errBoom)
	assert.Equal(t, int64(http.StatusInternalServerError), entry.Attrs["status"])
	assert.Equal(t, "/fail", entry.Attrs["path"])
}

func TestErrorHandlerLogsWrappedHTTPErrorCause(t *testing.T) {
	logger, hook := newLogRecorder()
	e := echo.New()
	e.HTTPErrorHandler = (&API{Logger: logger}).ErrorHandler
	e.POST("/x", func(_ *echo.Context) error {
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update plan").Wrap(errBoom)
	})

	rec := serveWithHeaders(e, http.MethodPost, "/x", nil)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Equal(t, "Failed to update plan", rec.Body.String())
	require.Len(t, hook.AllEntries(), 1)
	assert.ErrorIs(t, hook.LastEntry().Attrs["error"].(error), errBoom)
}

func TestErrorHandlerDoesNotLog4xx(t *testing.T) {
	e, hook := newErrorTestServer(t)

	rec := serveWithHeaders(e, http.MethodGet, "/bad", nil)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "title is required", rec.Body.String())

	rec = serveWithHeaders(e, http.MethodGet, "/missing", nil)
	assert.Equal(t, http.StatusNotFound, rec.Code)

	assert.Empty(t, hook.AllEntries())
}

func TestErrorHandlerResponseShapes(t *testing.T) {
	e, _ := newErrorTestServer(t)

	t.Run("plain request gets text", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodGet, "/bad", nil)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Header().Get(echo.HeaderContentType), "text/plain")
		assert.Empty(t, rec.Header().Get("HX-Trigger"))
	})

	t.Run("htmx request gets a toast event", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodGet, "/fail", map[string]string{"HX-Request": "true"})
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		var trigger map[string]map[string]string
		require.NoError(t, json.Unmarshal([]byte(rec.Header().Get("HX-Trigger")), &trigger))
		assert.Equal(t, map[string]string{"message": "Internal Server Error", "type": "error"}, trigger["toast"])
	})

	t.Run("boosted htmx request is treated as plain", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodGet, "/bad", map[string]string{"HX-Request": "true", "HX-Boosted": "true"})
		assert.Empty(t, rec.Header().Get("HX-Trigger"))
	})

	t.Run("api request gets JSON", func(t *testing.T) {
		for path, want := range map[string]struct {
			code    int
			message string
		}{
			"/api/fail": {http.StatusInternalServerError, "Internal Server Error"},
			"/api/bad":  {http.StatusBadRequest, "title is required"},
		} {
			rec := serveWithHeaders(e, http.MethodGet, path, map[string]string{"HX-Request": "true"})
			assert.Equal(t, want.code, rec.Code, path)
			assert.Contains(t, rec.Header().Get(echo.HeaderContentType), "application/json", path)
			var body map[string]string
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), path)
			assert.Equal(t, want.message, body["message"], path)
		}
	})

	t.Run("HEAD request gets no body", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodHead, "/fail", nil)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Empty(t, rec.Body.String())
	})
}

func TestErrorHandlerMapsConflictTo409(t *testing.T) {
	e, hook := newErrorTestServer(t)

	rec := serveWithHeaders(e, http.MethodGet, "/api/conflict", nil)
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.JSONEq(t, `{"message":"Conflict"}`, rec.Body.String())

	rec = serveWithHeaders(e, http.MethodGet, "/conflict", map[string]string{"HX-Request": "true"})
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.JSONEq(t, `{"toast":{"message":"Conflict","type":"error"}}`, rec.Header().Get("HX-Trigger"))

	assert.Empty(t, hook.AllEntries())
}

func TestHandlerDatabaseFailureIsLogged(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "stats@example.com", "password123")
	require.NoError(t, repo.Close())

	logger, hook := newLogRecorder()
	e := echo.New()
	e.HTTPErrorHandler = (&API{Logger: logger}).ErrorHandler
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set(mw.UserKey, *user)
			return next(c)
		}
	})
	e.GET("/partials/dashboard-stats", (&API{Repo: repo}).DashboardStatsPartial)

	rec := serveWithHeaders(e, http.MethodGet, "/partials/dashboard-stats", map[string]string{"HX-Request": "true"})

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Header().Get("HX-Trigger"), "Failed to load weekly stats")
	require.Len(t, hook.AllEntries(), 1)
	assert.Contains(t, hook.LastEntry().Attrs["error"].(error).Error(), "closed")
}

func TestHandlerErrorsUseTheErrorHandler(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "errors@example.com", "password123")
	e := newPushTestServer(t, repo, user)
	api := &API{Repo: repo}
	e.GET("/api/plans/:id/status", api.APIPlanStatus)
	e.POST("/plans/draft/title", api.UpdateDraftTitle)
	e.POST("/reading/:id/complete", api.CompleteReading)
	e.POST("/plans/draft/reading", api.AddDraftReading)

	t.Run("api errors are JSON messages", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodGet, "/api/plans/999/status", nil)
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.JSONEq(t, `{"message":"plan not found"}`, rec.Body.String())

		rec = postJSON(e, "/api/push/subscribe", `{"endpoint":"http://push.example/a"}`)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"message":"endpoint must use HTTPS"}`, rec.Body.String())
	})

	t.Run("htmx 4xx triggers a toast", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodPost, "/reading/abc/complete", map[string]string{"HX-Request": "true"})
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"toast":{"message":"Invalid reading ID","type":"error"}}`, rec.Header().Get("HX-Trigger"))

		req := httptest.NewRequest(http.MethodPost, "/plans/draft/title", strings.NewReader("title=%3Dcmd"))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
		req.Header.Set("HX-Request", "true")
		rec = httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Header().Get("HX-Trigger"), "Title cannot start with formula characters")

		rec = serveWithHeaders(e, http.MethodPost, "/plans/draft/reading", map[string]string{"HX-Request": "true"})
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Header().Get("HX-Trigger"), "Date and content are required")
	})

	t.Run("plain request keeps the text message", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodPost, "/reading/abc/complete", nil)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "Invalid reading ID", rec.Body.String())
	})
}
