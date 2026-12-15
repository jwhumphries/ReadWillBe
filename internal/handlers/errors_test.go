package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/labstack/echo/v5"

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

// loggedError returns the error attribute of a log entry.
func loggedError(t *testing.T, entry logEntry) error {
	t.Helper()
	err, ok := entry.Attrs["error"].(error)
	if !ok {
		t.Fatalf("log entry error attr = %#v, want an error", entry.Attrs["error"])
	}
	return err
}

// requireEntries fails the test unless hook holds exactly n log entries.
func requireEntries(t *testing.T, hook *logRecorder, n int) {
	t.Helper()
	if got := hook.AllEntries(); len(got) != n {
		t.Fatalf("log entries = %d (%v), want %d", len(got), got, n)
	}
}

// assertNoEntries reports an error if hook holds any log entries.
func assertNoEntries(t *testing.T, hook *logRecorder) {
	t.Helper()
	if got := hook.AllEntries(); len(got) != 0 {
		t.Errorf("log entries = %v, want none", got)
	}
}

// assertStatus reports an error unless rec has the given status code.
func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Errorf("status = %d, want %d (body %q)", rec.Code, want, rec.Body.String())
	}
}

func TestErrorHandlerLogsUnknownErrorWithCause(t *testing.T) {
	e, hook := newErrorTestServer(t)

	rec := serveWithHeaders(e, http.MethodGet, "/fail", nil)

	assertStatus(t, rec, http.StatusInternalServerError)
	if got := rec.Body.String(); got != "Internal Server Error" {
		t.Errorf("body = %q, want %q", got, "Internal Server Error")
	}
	if strings.Contains(rec.Body.String(), "disk on fire") {
		t.Errorf("body %q leaks the cause", rec.Body.String())
	}

	requireEntries(t, hook, 1)
	entry := hook.LastEntry()
	if entry.Level != slog.LevelError {
		t.Errorf("level = %v, want %v", entry.Level, slog.LevelError)
	}
	if err := loggedError(t, entry); !errors.Is(err, errBoom) {
		t.Errorf("logged error = %v, want errBoom", err)
	}
	if got := entry.Attrs["status"]; got != int64(http.StatusInternalServerError) {
		t.Errorf("status attr = %#v, want int64(%d)", got, http.StatusInternalServerError)
	}
	if got := entry.Attrs["path"]; got != "/fail" {
		t.Errorf("path attr = %#v, want %q", got, "/fail")
	}
}

func TestErrorHandlerLogsWrappedHTTPErrorCause(t *testing.T) {
	logger, hook := newLogRecorder()
	e := echo.New()
	e.HTTPErrorHandler = (&API{Logger: logger}).ErrorHandler
	e.POST("/x", func(_ *echo.Context) error {
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update plan").Wrap(errBoom)
	})

	rec := serveWithHeaders(e, http.MethodPost, "/x", nil)

	assertStatus(t, rec, http.StatusInternalServerError)
	if got := rec.Body.String(); got != "Failed to update plan" {
		t.Errorf("body = %q, want %q", got, "Failed to update plan")
	}
	requireEntries(t, hook, 1)
	if err := loggedError(t, hook.LastEntry()); !errors.Is(err, errBoom) {
		t.Errorf("logged error = %v, want errBoom", err)
	}
}

func TestErrorHandlerDoesNotLog4xx(t *testing.T) {
	e, hook := newErrorTestServer(t)

	rec := serveWithHeaders(e, http.MethodGet, "/bad", nil)
	assertStatus(t, rec, http.StatusBadRequest)
	if got := rec.Body.String(); got != "title is required" {
		t.Errorf("body = %q, want %q", got, "title is required")
	}

	rec = serveWithHeaders(e, http.MethodGet, "/missing", nil)
	assertStatus(t, rec, http.StatusNotFound)

	assertNoEntries(t, hook)
}

func TestErrorHandlerResponseShapes(t *testing.T) {
	e, _ := newErrorTestServer(t)

	t.Run("plain request gets text", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodGet, "/bad", nil)
		assertStatus(t, rec, http.StatusBadRequest)
		if ct := rec.Header().Get(echo.HeaderContentType); !strings.Contains(ct, "text/plain") {
			t.Errorf("Content-Type = %q, want text/plain", ct)
		}
		if got := rec.Header().Get("HX-Trigger"); got != "" {
			t.Errorf("HX-Trigger = %q, want empty", got)
		}
	})

	t.Run("htmx request gets a toast event", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodGet, "/fail", map[string]string{"HX-Request": "true"})
		assertStatus(t, rec, http.StatusInternalServerError)

		var trigger map[string]map[string]string
		if err := json.Unmarshal([]byte(rec.Header().Get("HX-Trigger")), &trigger); err != nil {
			t.Fatalf("HX-Trigger %q: %v", rec.Header().Get("HX-Trigger"), err)
		}
		want := map[string]string{"message": "Internal Server Error", "type": "error"}
		if got := trigger["toast"]; !reflect.DeepEqual(got, want) {
			t.Errorf("toast = %v, want %v", got, want)
		}
	})

	t.Run("boosted htmx request is treated as plain", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodGet, "/bad", map[string]string{"HX-Request": "true", "HX-Boosted": "true"})
		if got := rec.Header().Get("HX-Trigger"); got != "" {
			t.Errorf("HX-Trigger = %q, want empty", got)
		}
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
			if rec.Code != want.code {
				t.Errorf("%s: status = %d, want %d", path, rec.Code, want.code)
			}
			if ct := rec.Header().Get(echo.HeaderContentType); !strings.Contains(ct, "application/json") {
				t.Errorf("%s: Content-Type = %q, want application/json", path, ct)
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("%s: body %q: %v", path, rec.Body.String(), err)
			}
			if body["message"] != want.message {
				t.Errorf("%s: message = %q, want %q", path, body["message"], want.message)
			}
		}
	})

	t.Run("HEAD request gets no body", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodHead, "/fail", nil)
		assertStatus(t, rec, http.StatusInternalServerError)
		if got := rec.Body.String(); got != "" {
			t.Errorf("body = %q, want empty", got)
		}
	})
}

func TestErrorHandlerMapsConflictTo409(t *testing.T) {
	e, hook := newErrorTestServer(t)

	rec := serveWithHeaders(e, http.MethodGet, "/api/conflict", nil)
	assertStatus(t, rec, http.StatusConflict)
	assertJSONEq(t, `{"message":"Conflict"}`, rec.Body.String())

	rec = serveWithHeaders(e, http.MethodGet, "/conflict", map[string]string{"HX-Request": "true"})
	assertStatus(t, rec, http.StatusConflict)
	assertJSONEq(t, `{"toast":{"message":"Conflict","type":"error"}}`, rec.Header().Get("HX-Trigger"))

	assertNoEntries(t, hook)
}

func TestHandlerDatabaseFailureIsLogged(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "stats@example.com", "password123")
	if err := repo.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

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

	assertStatus(t, rec, http.StatusInternalServerError)
	if got := rec.Header().Get("HX-Trigger"); !strings.Contains(got, "Failed to load weekly stats") {
		t.Errorf("HX-Trigger = %q, want it to contain %q", got, "Failed to load weekly stats")
	}
	requireEntries(t, hook, 1)
	if err := loggedError(t, hook.LastEntry()); !strings.Contains(err.Error(), "closed") {
		t.Errorf("logged error = %q, want it to contain %q", err.Error(), "closed")
	}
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
		assertStatus(t, rec, http.StatusNotFound)
		assertJSONEq(t, `{"message":"plan not found"}`, rec.Body.String())

		rec = postJSON(e, "/api/push/subscribe", `{"endpoint":"http://push.example/a"}`)
		assertStatus(t, rec, http.StatusBadRequest)
		assertJSONEq(t, `{"message":"endpoint must use HTTPS"}`, rec.Body.String())
	})

	t.Run("htmx 4xx triggers a toast", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodPost, "/reading/abc/complete", map[string]string{"HX-Request": "true"})
		assertStatus(t, rec, http.StatusBadRequest)
		assertJSONEq(t, `{"toast":{"message":"Invalid reading ID","type":"error"}}`, rec.Header().Get("HX-Trigger"))

		req := httptest.NewRequest(http.MethodPost, "/plans/draft/title", strings.NewReader("title=%3Dcmd"))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
		req.Header.Set("HX-Request", "true")
		rec = httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assertStatus(t, rec, http.StatusBadRequest)
		if got := rec.Header().Get("HX-Trigger"); !strings.Contains(got, "Title cannot start with formula characters") {
			t.Errorf("HX-Trigger = %q, want the formula-character message", got)
		}

		rec = serveWithHeaders(e, http.MethodPost, "/plans/draft/reading", map[string]string{"HX-Request": "true"})
		assertStatus(t, rec, http.StatusBadRequest)
		if got := rec.Header().Get("HX-Trigger"); !strings.Contains(got, "Date and content are required") {
			t.Errorf("HX-Trigger = %q, want the required-fields message", got)
		}
	})

	t.Run("plain request keeps the text message", func(t *testing.T) {
		rec := serveWithHeaders(e, http.MethodPost, "/reading/abc/complete", nil)
		assertStatus(t, rec, http.StatusBadRequest)
		if got := rec.Body.String(); got != "Invalid reading ID" {
			t.Errorf("body = %q, want %q", got, "Invalid reading ID")
		}
	})
}
