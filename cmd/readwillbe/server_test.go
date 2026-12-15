package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"

	"github.com/jwhumphries/readwillbe/internal/cache"
	"github.com/jwhumphries/readwillbe/internal/config"
	"github.com/jwhumphries/readwillbe/internal/handlers"
)

func newTestAPI(t *testing.T, cfg config.Config) *handlers.API {
	t.Helper()
	return &handlers.API{
		Logger:    slog.New(slog.DiscardHandler),
		Config:    cfg,
		Repo:      setupTestRepo(t),
		FS:        afero.NewMemMapFs(),
		UserCache: cache.NewUserCache(5 * time.Minute),
		Hasher:    newTestHasher(),
		Jobs:      handlers.NewJobs(t.Context(), &sync.WaitGroup{}),
	}
}

func newTestServer(t *testing.T, api *handlers.API) *echo.Echo {
	t.Helper()
	e, err := newServer(api, fstest.MapFS{"assets/app.js": {Data: []byte("app")}})
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	return e
}

func TestNewServer_RouteTable(t *testing.T) {
	e := newTestServer(t, newTestAPI(t, config.Config{AllowSignup: true}))

	var got []string
	for _, r := range e.Router().Routes() {
		got = append(got, r.Method+" "+r.Path)
	}
	sort.Strings(got)

	want := []string{
		"DELETE /plans/:id",
		"DELETE /plans/:id/readings/:reading_id",
		"DELETE /plans/draft",
		"DELETE /plans/draft/reading/:id",
		"GET /",
		"GET /account",
		"GET /api/notifications/count",
		"GET /api/notifications/readings",
		"GET /api/plans/:id/status",
		"GET /auth/sign-in",
		"GET /auth/sign-up",
		"GET /dashboard",
		"GET /healthz",
		"GET /history",
		"GET /notifications/count",
		"GET /notifications/dropdown",
		"GET /partials/dashboard-stats",
		"GET /plans",
		"GET /plans/:id/edit",
		"GET /plans/create",
		"GET /plans/create-manual",
		"GET /plans/draft/reading/:id",
		"GET /plans/draft/reading/:id/edit",
		"GET /serviceWorker.js",
		"GET /static/assets/*",
		"HEAD /serviceWorker.js",
		"HEAD /static/assets/*",
		"POST /account/settings",
		"POST /account/test-email",
		"POST /api/push/subscribe",
		"POST /api/push/unsubscribe",
		"POST /api/push/unsubscribe-all",
		"POST /auth/sign-in",
		"POST /auth/sign-out",
		"POST /auth/sign-up",
		"POST /plans/:id/edit",
		"POST /plans/:id/rename",
		"POST /plans/create",
		"POST /plans/create-manual",
		"POST /plans/draft/reading",
		"POST /plans/draft/title",
		"POST /reading/:id/complete",
		"POST /reading/:id/uncomplete",
		"POST /reading/:id/update",
		"PUT /api/plans/draft",
		"PUT /plans/draft/reading/:id",
	}
	assert.Equal(t, want, got)
}

func TestNewServer_SignUpRoutesFollowConfig(t *testing.T) {
	e := newTestServer(t, newTestAPI(t, config.Config{AllowSignup: false}))

	req := httptest.NewRequest(http.MethodGet, "/auth/sign-up", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestNewServer_UnauthenticatedDashboardRedirects(t *testing.T) {
	e := newTestServer(t, newTestAPI(t, config.Config{}))

	req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/auth/sign-in", rec.Header().Get("Location"))
}

func TestNewServer_ServesBuiltAssetsAndServiceWorker(t *testing.T) {
	e := newTestServer(t, newTestAPI(t, config.Config{}))

	for path, want := range map[string]string{
		"/static/assets/app.js": "public, max-age=31536000, immutable",
		"/serviceWorker.js":     "no-cache",
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, http.StatusOK, rec.Code, path)
		assert.Equal(t, want, rec.Header().Get("Cache-Control"), path)
	}
}
