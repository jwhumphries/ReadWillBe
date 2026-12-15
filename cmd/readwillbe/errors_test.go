package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errBoom = errors.New("disk on fire")

func newErrorTestServer(t *testing.T) (*echo.Echo, *logtest.Hook) {
	t.Helper()
	logger, hook := logtest.NewNullLogger()
	e := echo.New()
	e.HTTPErrorHandler = errorHandler(logger)
	fail := func(_ *echo.Context) error { return errBoom }
	bad := func(_ *echo.Context) error { return echo.NewHTTPError(http.StatusBadRequest, "title is required") }
	e.GET("/fail", fail)
	e.HEAD("/fail", fail)
	e.GET("/bad", bad)
	e.GET("/api/fail", fail)
	e.GET("/api/bad", bad)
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
	assert.Equal(t, logrus.ErrorLevel, entry.Level)
	assert.ErrorIs(t, entry.Data[logrus.ErrorKey].(error), errBoom)
	assert.Equal(t, http.StatusInternalServerError, entry.Data["status"])
	assert.Equal(t, "/fail", entry.Data["path"])
}

func TestErrorHandlerLogsWrappedHTTPErrorCause(t *testing.T) {
	logger, hook := logtest.NewNullLogger()
	e := echo.New()
	e.HTTPErrorHandler = errorHandler(logger)
	e.POST("/x", func(_ *echo.Context) error {
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update plan").Wrap(errBoom)
	})

	rec := serveWithHeaders(e, http.MethodPost, "/x", nil)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Equal(t, "Failed to update plan", rec.Body.String())
	require.Len(t, hook.AllEntries(), 1)
	assert.ErrorIs(t, hook.LastEntry().Data[logrus.ErrorKey].(error), errBoom)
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

func TestHandlerDatabaseFailureIsLogged(t *testing.T) {
	db := setupTestDB(t)
	user := createTestUser(t, db, "stats@example.com", "password123")
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	logger, hook := logtest.NewNullLogger()
	e := echo.New()
	e.HTTPErrorHandler = errorHandler(logger)
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set(UserKey, *user)
			return next(c)
		}
	})
	e.GET("/partials/dashboard-stats", dashboardStatsPartial(db))

	rec := serveWithHeaders(e, http.MethodGet, "/partials/dashboard-stats", map[string]string{"HX-Request": "true"})

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Header().Get("HX-Trigger"), "Failed to load weekly stats")
	require.Len(t, hook.AllEntries(), 1)
	assert.Contains(t, hook.LastEntry().Data[logrus.ErrorKey].(error).Error(), "closed")
}
