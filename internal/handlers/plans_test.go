package handlers

import (
	"context"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/cache"
	"github.com/jwhumphries/readwillbe/internal/config"
	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"

	"github.com/labstack/echo/v5"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestRepo(t *testing.T) *repository.Repo {
	t.Helper()
	repo, err := repository.Open(":memory:", slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.Close() })
	return repo
}

// uploadCSV posts csvContent as a new plan for user, runs the background
// import, and waits for it to finish. With shutdown, the import starts on a
// context that has already ended, as when the server stops mid-import.
func uploadCSV(t *testing.T, repo *repository.Repo, user model.User, title, csvContent string, shutdown bool) model.Plan {
	t.Helper()
	jobsCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if shutdown {
		cancel()
	}
	body := new(strings.Builder)
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("title", title)
	part, _ := writer.CreateFormFile("csv", "readings.csv")
	_, _ = part.Write([]byte(csvContent))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/plans/create", strings.NewReader(body.String()))
	req.Header.Set(echo.HeaderContentType, writer.FormDataContentType())
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set(mw.UserKey, user)

	var wg sync.WaitGroup
	api := &API{FS: afero.NewMemMapFs(), Repo: repo, Jobs: NewJobs(jobsCtx, &wg)}
	require.NoError(t, api.CreatePlan(c))
	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/plans", rec.Header().Get("Location"))

	wg.Wait()
	return planTitled(t, repo, &user, title)
}

func createUploader(t *testing.T, repo *repository.Repo) model.User {
	t.Helper()
	user := model.User{Email: "test@example.com", Name: "Test User"}
	require.NoError(t, repo.CreateUser(t.Context(), &user))
	return user
}

func TestCreatePlan_BackgroundProcessing(t *testing.T) {
	repo := setupTestRepo(t)
	user := createUploader(t, repo)

	plan := uploadCSV(t, repo, user, "Test Plan", `date,reading
2025-01-01,Genesis 1
2025-01-02,Genesis 2`, false)

	assert.Equal(t, "active", plan.Status)
	assert.Len(t, plan.Readings, 2)
}

func TestCreatePlan_BackgroundProcessingFailure(t *testing.T) {
	repo := setupTestRepo(t)
	user := createUploader(t, repo)

	plan := uploadCSV(t, repo, user, "Failed Plan", `date,reading
invalid-row`, false)

	assert.Equal(t, "failed", plan.Status)
	assert.Contains(t, plan.ErrorMessage, "reading CSV")
}

// An import cut short by shutdown must not leave the plan processing forever.
func TestCreatePlan_ImportInterruptedByShutdownFails(t *testing.T) {
	repo := setupTestRepo(t)
	user := createUploader(t, repo)
	plan := uploadCSV(t, repo, user, "Interrupted Plan", `date,reading
2025-01-01,Genesis 1`, true)

	assert.Equal(t, "failed", plan.Status)
	assert.Contains(t, plan.ErrorMessage, "interrupted")
	assert.Empty(t, plan.Readings)
}

func TestUserCache(t *testing.T) {
	cache := cache.NewUserCache(100 * time.Millisecond)
	user := model.User{
		ID:    1,
		Email: "cache@example.com",
	}

	// Set
	cache.Set(user)

	// Get Hit
	got, found := cache.Get(1)
	assert.True(t, found)
	assert.Equal(t, user.Email, got.Email)

	// Get Miss (wrong ID)
	_, found = cache.Get(2)
	assert.False(t, found)

	// Expiration
	time.Sleep(150 * time.Millisecond)
	_, found = cache.Get(1)
	assert.False(t, found, "Should have expired")
}

func TestDeletePlan(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "test@example.com", "password123")
	plan := createTestPlan(t, repo, user, "Plan to Delete")

	t.Run("successfully delete plan", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.DELETE("/plans/:id", (&API{Repo: repo}).DeletePlan)

		req := httptest.NewRequest("DELETE", fmt.Sprintf("/plans/%d", plan.ID), nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		_, err := repo.PlanForUser(t.Context(), user.ID, plan.ID)
		assert.ErrorIs(t, err, repository.ErrNotFound)
	})

	t.Run("delete non-existent plan", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.DELETE("/plans/:id", (&API{Repo: repo}).DeletePlan)

		req := httptest.NewRequest("DELETE", "/plans/99999", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 404, rec.Code)
	})

	t.Run("unauthenticated request", func(t *testing.T) {
		e := echo.New()
		e.DELETE("/plans/:id", (&API{Repo: repo}).DeletePlan)

		req := httptest.NewRequest("DELETE", fmt.Sprintf("/plans/%d", plan.ID), nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 302, rec.Code)
	})
}

func TestRenamePlan(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "test@example.com", "password123")
	plan := createTestPlan(t, repo, user, "Original Title")

	t.Run("successfully rename plan", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/plans/:id/rename", (&API{Repo: repo}).RenamePlan)

		form := fmt.Sprintf("title=%s", "New Title")
		req := httptest.NewRequest("POST", fmt.Sprintf("/plans/%d/rename", plan.ID), strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		updated, err := repo.PlanForUser(t.Context(), user.ID, plan.ID)
		require.NoError(t, err)
		assert.Equal(t, "New Title", updated.Title)
	})

	t.Run("rename with empty title", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/plans/:id/rename", (&API{Repo: repo}).RenamePlan)

		form := "title="
		req := httptest.NewRequest("POST", fmt.Sprintf("/plans/%d/rename", plan.ID), strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 400, rec.Code)
	})

	t.Run("rename non-existent plan", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/plans/:id/rename", (&API{Repo: repo}).RenamePlan)

		form := "title=New Title"
		req := httptest.NewRequest("POST", "/plans/99999/rename", strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 404, rec.Code)
	})
}

func TestEditPlan(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "test_edit@example.com", "password123")
	plan := createTestPlan(t, repo, user, "Original Title")

	// Create initial readings with DateType
	readings := []model.Reading{
		{PlanID: plan.ID, Date: timeMustParse("2025-01-01"), DateType: model.DateTypeDay, Content: "Reading 1", Status: model.StatusPending},
		{PlanID: plan.ID, Date: timeMustParse("2025-01-02"), DateType: model.DateTypeDay, Content: "Reading 2", Status: model.StatusPending},
	}
	require.NoError(t, repo.EditPlan(t.Context(), plan.ID, repository.PlanEdit{Title: plan.Title, Create: readings}))

	t.Run("successfully update plan", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/plans/:id/edit", (&API{Config: config.Config{}, Repo: repo}).EditPlan)

		// Prepare JSON payload for readings
		// 1. Update Reading 1
		// 2. Remove Reading 2
		// 3. Add Reading 3

		readingsJSON := fmt.Sprintf(`[
			{"id": "%d", "date": "2025-01-01", "content": "Updated Reading 1"},
			{"id": "new-uuid", "date": "2025-01-03", "content": "Reading 3"}
		]`, readings[0].ID)

		form := make(url.Values)
		form.Set("title", "Updated Title")
		form.Set("readingsJSON", readingsJSON)

		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/plans/%d/edit", plan.ID), strings.NewReader(form.Encode()))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusFound, rec.Code)
		assert.Equal(t, "/plans", rec.Header().Get("Location"))

		// Verify updates in DB
		updatedPlan, err := repo.PlanWithReadings(t.Context(), user.ID, plan.ID)
		require.NoError(t, err)

		assert.Equal(t, "Updated Title", updatedPlan.Title)
		assert.Len(t, updatedPlan.Readings, 2)

		// Verify readings
		foundUpdated := false
		foundNew := false

		for _, r := range updatedPlan.Readings {
			if r.ID == readings[0].ID {
				assert.Equal(t, "Updated Reading 1", r.Content)
				assert.Equal(t, model.DateTypeDay, r.DateType, "DateType should be preserved on update")
				foundUpdated = true
			} else if r.Content == "Reading 3" {
				assert.Equal(t, "2025-01-03", r.Date.Format("2006-01-02"))
				assert.Equal(t, model.DateTypeDay, r.DateType, "DateType should be set on new reading")
				foundNew = true
			} else if r.ID == readings[1].ID {
				assert.Fail(t, "Reading 2 should have been deleted")
			}
		}

		assert.True(t, foundUpdated, "Existing reading was not updated")
		assert.True(t, foundNew, "New reading was not created")
	})

	t.Run("invalid readings JSON", func(t *testing.T) {
		e := echo.New()
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set(mw.UserKey, *user)
				return next(c)
			}
		})
		e.POST("/plans/:id/edit", (&API{Config: config.Config{}, Repo: repo}).EditPlan)

		form := make(url.Values)
		form.Set("title", "Updated Title")
		form.Set("readingsJSON", "invalid-json")

		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/plans/%d/edit", plan.ID), strings.NewReader(form.Encode()))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, 422, rec.Code)
	})
}

// Helper to parse time for tests
func timeMustParse(value string) time.Time {
	t, err := time.Parse("2006-01-02", value)
	if err != nil {
		panic(err)
	}
	return t
}

// planTitled returns user's plan with the given title, or a zero plan. It
// does not fail the test, so it is safe inside assert.Eventually.
func planTitled(t *testing.T, repo *repository.Repo, user *model.User, title string) model.Plan {
	t.Helper()
	plans, err := repo.PlansForUser(t.Context(), user.ID)
	if err != nil {
		return model.Plan{}
	}
	for _, p := range plans {
		if p.Title == title {
			return p
		}
	}
	return model.Plan{}
}
