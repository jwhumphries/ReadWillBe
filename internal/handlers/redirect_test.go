package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jwhumphries/readwillbe/internal/cache"
	"github.com/jwhumphries/readwillbe/internal/config"
	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"
)

// mutationRouter wires the delete routes as runServer does, including method
// override, the session middleware and the GET /plans page the redirect lands
// on. It returns the session cookie for user.
func mutationRouter(t *testing.T, repo *repository.Repo, user *model.User) (*echo.Echo, *http.Cookie) {
	t.Helper()
	token, err := repo.CreateSession(t.Context(), user.ID, mw.SessionDuration)
	require.NoError(t, err)
	e := echo.New()
	e.Pre(mw.MethodOverride())
	e.Use(mw.UserMiddleware(repo, cache.NewUserCache(time.Minute), config.Config{}))
	e.GET("/plans", func(c *echo.Context) error { return c.String(http.StatusOK, "plans") })
	e.DELETE("/plans/draft", (&API{Repo: repo}).DeleteDraft)
	e.DELETE("/plans/:id", (&API{Repo: repo}).DeletePlan)
	return e, &http.Cookie{Name: mw.SessionCookieName, Value: token}
}

func serve(e *echo.Echo, cookie *http.Cookie, method, target string, form url.Values, htmx bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if form != nil {
		req = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	}
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestDeleteMutations_RedirectShape(t *testing.T) {
	tests := []struct {
		name   string
		method string
		target func(plan *model.Plan) string
		form   url.Values
		htmx   bool
	}{
		{
			name:   "plan delete via htmx",
			method: http.MethodDelete,
			target: func(p *model.Plan) string { return fmt.Sprintf("/plans/%d", p.ID) },
			htmx:   true,
		},
		{
			name:   "plan delete via form method override",
			method: http.MethodPost,
			target: func(p *model.Plan) string { return fmt.Sprintf("/plans/%d", p.ID) },
			form:   url.Values{"_method": {"DELETE"}},
		},
		{
			name:   "draft cancel via htmx",
			method: http.MethodDelete,
			target: func(*model.Plan) string { return "/plans/draft" },
			htmx:   true,
		},
		{
			name:   "draft cancel plain",
			method: http.MethodDelete,
			target: func(*model.Plan) string { return "/plans/draft" },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupTestRepo(t)
			user := createTestUser(t, repo, "test@example.com", "password123")
			plan := createTestPlan(t, repo, user, "Plan")
			e, cookie := mutationRouter(t, repo, user)
			sess, err := repo.SessionByToken(t.Context(), cookie.Value)
			require.NoError(t, err)
			require.NoError(t, repo.SaveSessionDraft(t.Context(), sess.ID, `{"title":"Draft"}`))

			rec := serve(e, cookie, tt.method, tt.target(plan), tt.form, tt.htmx)

			if tt.htmx {
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.Equal(t, "/plans", rec.Header().Get("HX-Location"))
				assert.Empty(t, rec.Header().Get(echo.HeaderLocation))
			} else {
				assert.Equal(t, http.StatusSeeOther, rec.Code)
				assert.Equal(t, "/plans", rec.Header().Get(echo.HeaderLocation))
				assert.Empty(t, rec.Header().Get("HX-Location"))
			}

			// The follow-up request must resolve: htmx issues a GET for
			// HX-Location, and browsers switch to GET after a 303.
			follow := serve(e, cookie, http.MethodGet, "/plans", nil, tt.htmx)
			assert.Equal(t, http.StatusOK, follow.Code)

			if tt.target(plan) == "/plans/draft" {
				draft, err := repo.SessionDraft(t.Context(), sess.ID)
				require.NoError(t, err)
				assert.Empty(t, draft)
			}
		})
	}
}

// A 302 after DELETE is replayed as DELETE by fetch/XHR, and there is no
// DELETE /plans route.
func TestDeleteMutations_RedirectTargetHasNoDeleteRoute(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "test@example.com", "password123")
	e, cookie := mutationRouter(t, repo, user)

	rec := serve(e, cookie, http.MethodDelete, "/plans", nil, true)
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}
