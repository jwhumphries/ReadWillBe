package handlers

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompleteReading(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")
	plan := createTestPlan(t, repo, user, "Test Plan")
	reading := createTestReading(t, repo, plan, "Genesis 1", time.Now())

	t.Run("successfully complete reading", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/reading/:id/complete", (&API{Repo: repo}).CompleteReading)

		req := httptest.NewRequest("POST", fmt.Sprintf("/reading/%d/complete", reading.ID), nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		updated := storedReading(t, repo, user, reading.ID)
		assert.Equal(t, model.StatusCompleted, updated.Status)
		assert.NotNil(t, updated.CompletedAt)
	})

	t.Run("unauthenticated request", func(t *testing.T) {
		e := echo.New()
		e.POST("/reading/:id/complete", (&API{Repo: repo}).CompleteReading)

		req := httptest.NewRequest("POST", fmt.Sprintf("/reading/%d/complete", reading.ID), nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 302, rec.Code)
	})

	t.Run("invalid reading ID", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/reading/:id/complete", (&API{Repo: repo}).CompleteReading)

		req := httptest.NewRequest("POST", "/reading/99999/complete", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 404, rec.Code)
	})
}

func TestUncompleteReading(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")
	plan := createTestPlan(t, repo, user, "Test Plan")
	reading := createTestReading(t, repo, plan, "Genesis 1", time.Now())

	require.NoError(t, repo.CompleteReading(t.Context(), user.ID, reading.ID))

	t.Run("successfully uncomplete reading", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/reading/:id/uncomplete", (&API{Repo: repo}).UncompleteReading)

		req := httptest.NewRequest("POST", fmt.Sprintf("/reading/%d/uncomplete", reading.ID), nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		updated := storedReading(t, repo, user, reading.ID)
		assert.Equal(t, model.StatusPending, updated.Status)
		assert.Nil(t, updated.CompletedAt)
	})

	t.Run("unauthenticated request", func(t *testing.T) {
		e := echo.New()
		e.POST("/reading/:id/uncomplete", (&API{Repo: repo}).UncompleteReading)

		req := httptest.NewRequest("POST", fmt.Sprintf("/reading/%d/uncomplete", reading.ID), nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 302, rec.Code)
	})
}

func TestUpdateReading(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")
	plan := createTestPlan(t, repo, user, "Test Plan")
	reading := createTestReading(t, repo, plan, "Genesis 1", time.Now())

	t.Run("successfully update reading content", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/reading/:id/update", (&API{Repo: repo}).UpdateReading)

		form := url.Values{}
		form.Set("content", "Genesis 1-3")

		req := httptest.NewRequest("POST", fmt.Sprintf("/reading/%d/update", reading.ID), strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		updated := storedReading(t, repo, user, reading.ID)
		assert.Equal(t, "Genesis 1-3", updated.Content)
	})

	t.Run("update with empty content", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/reading/:id/update", (&API{Repo: repo}).UpdateReading)

		form := url.Values{}
		form.Set("content", "")

		req := httptest.NewRequest("POST", fmt.Sprintf("/reading/%d/update", reading.ID), strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 400, rec.Code)
	})

	t.Run("update non-existent reading", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/reading/:id/update", (&API{Repo: repo}).UpdateReading)

		form := url.Values{}
		form.Set("content", "New content")

		req := httptest.NewRequest("POST", "/reading/99999/update", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 404, rec.Code)
	})

	t.Run("unauthenticated request", func(t *testing.T) {
		e := echo.New()
		e.POST("/reading/:id/update", (&API{Repo: repo}).UpdateReading)

		form := url.Values{}
		form.Set("content", "New content")

		req := httptest.NewRequest("POST", fmt.Sprintf("/reading/%d/update", reading.ID), strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 302, rec.Code)
	})
}

// storedReading returns one of user's readings as stored.
func storedReading(t *testing.T, repo *repository.Repo, user *model.User, id uint) model.Reading {
	t.Helper()
	unfinished, err := repo.UnfinishedReadings(t.Context(), user.ID)
	require.NoError(t, err)
	completed, err := repo.CompletedReadings(t.Context(), user.ID)
	require.NoError(t, err)
	for _, r := range append(unfinished, completed...) {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("reading %d not found", id)
	return model.Reading{}
}
