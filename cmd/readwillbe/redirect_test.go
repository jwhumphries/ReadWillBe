package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gorilla/sessions"
	"github.com/labstack/echo-contrib/v5/session"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"

	mw "readwillbe/internal/middleware"
	"readwillbe/internal/model"
)

// mutationRouter wires the delete routes as runServer does, including method
// override and the GET /plans page the redirect lands on.
func mutationRouter(t *testing.T, db *gorm.DB, user *model.User) *echo.Echo {
	t.Helper()
	e := echo.New()
	e.Pre(mw.MethodOverride())
	e.Use(session.Middleware(sessions.NewCookieStore([]byte("0123456789abcdef0123456789abcdef"))))
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set(mw.UserKey, *user)
			return next(c)
		}
	})
	e.GET("/plans", func(c *echo.Context) error { return c.String(http.StatusOK, "plans") })
	e.DELETE("/plans/draft", deleteDraft())
	e.DELETE("/plans/:id", deletePlan(db))
	return e
}

func serve(e *echo.Echo, method, target string, form url.Values, htmx bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if form != nil {
		req = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	}
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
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
			db := setupTestDB(t)
			user := createTestUser(t, db, "test@example.com", "password123")
			plan := createTestPlan(t, db, user, "Plan")
			e := mutationRouter(t, db, user)

			rec := serve(e, tt.method, tt.target(plan), tt.form, tt.htmx)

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
			follow := serve(e, http.MethodGet, "/plans", nil, tt.htmx)
			assert.Equal(t, http.StatusOK, follow.Code)
		})
	}
}

// A 302 after DELETE is replayed as DELETE by fetch/XHR, and there is no
// DELETE /plans route.
func TestDeleteMutations_RedirectTargetHasNoDeleteRoute(t *testing.T) {
	db := setupTestDB(t)
	user := createTestUser(t, db, "test@example.com", "password123")
	e := mutationRouter(t, db, user)

	rec := serve(e, http.MethodDelete, "/plans", nil, true)
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}
