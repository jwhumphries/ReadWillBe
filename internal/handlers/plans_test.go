package handlers

import (
	"context"
	"errors"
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
)

func setupTestRepo(t *testing.T) *repository.Repo {
	t.Helper()
	repo, err := repository.Open(":memory:", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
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
	if err := api.CreatePlan(c); err != nil {
		t.Fatalf("CreatePlan: %v", err)
	}
	if rec.Code != http.StatusFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if got := rec.Header().Get("Location"); got != "/plans" {
		t.Errorf("Location = %q, want %q", got, "/plans")
	}

	wg.Wait()
	return planTitled(t, repo, &user, title)
}

func createUploader(t *testing.T, repo *repository.Repo) model.User {
	t.Helper()
	user := model.User{Email: "test@example.com", Name: "Test User"}
	if err := repo.CreateUser(t.Context(), &user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return user
}

func TestCreatePlan_BackgroundProcessing(t *testing.T) {
	repo := setupTestRepo(t)
	user := createUploader(t, repo)

	plan := uploadCSV(t, repo, user, "Test Plan", `date,reading
2025-01-01,Genesis 1
2025-01-02,Genesis 2`, false)

	if plan.Status != "active" {
		t.Errorf("Status = %q, want %q (error %q)", plan.Status, "active", plan.ErrorMessage)
	}
	if len(plan.Readings) != 2 {
		t.Errorf("len(Readings) = %d, want 2", len(plan.Readings))
	}
}

func TestCreatePlan_BackgroundProcessingFailure(t *testing.T) {
	repo := setupTestRepo(t)
	user := createUploader(t, repo)

	plan := uploadCSV(t, repo, user, "Failed Plan", `date,reading
invalid-row`, false)

	if plan.Status != "failed" {
		t.Errorf("Status = %q, want %q", plan.Status, "failed")
	}
	if !strings.Contains(plan.ErrorMessage, "reading CSV") {
		t.Errorf("ErrorMessage = %q, want it to contain %q", plan.ErrorMessage, "reading CSV")
	}
}

// An import cut short by shutdown must not leave the plan processing forever.
func TestCreatePlan_ImportInterruptedByShutdownFails(t *testing.T) {
	repo := setupTestRepo(t)
	user := createUploader(t, repo)
	plan := uploadCSV(t, repo, user, "Interrupted Plan", `date,reading
2025-01-01,Genesis 1`, true)

	if plan.Status != "failed" {
		t.Errorf("Status = %q, want %q", plan.Status, "failed")
	}
	if !strings.Contains(plan.ErrorMessage, "interrupted") {
		t.Errorf("ErrorMessage = %q, want it to contain %q", plan.ErrorMessage, "interrupted")
	}
	if len(plan.Readings) != 0 {
		t.Errorf("len(Readings) = %d, want 0", len(plan.Readings))
	}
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
	if !found {
		t.Error("Get(1) found = false, want true")
	}
	if got.Email != user.Email {
		t.Errorf("Email = %q, want %q", got.Email, user.Email)
	}

	// Get Miss (wrong ID)
	if _, found = cache.Get(2); found {
		t.Error("Get(2) found = true, want false")
	}

	// Expiration
	time.Sleep(150 * time.Millisecond)
	if _, found = cache.Get(1); found {
		t.Error("Should have expired")
	}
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

		if _, err := repo.PlanForUser(t.Context(), user.ID, plan.ID); !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("PlanForUser after delete error = %v, want ErrNotFound", err)
		}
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
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("unauthenticated request", func(t *testing.T) {
		e := echo.New()
		e.DELETE("/plans/:id", (&API{Repo: repo}).DeletePlan)

		req := httptest.NewRequest("DELETE", fmt.Sprintf("/plans/%d", plan.ID), nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusFound {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusFound)
		}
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
		if err != nil {
			t.Fatalf("PlanForUser: %v", err)
		}
		if updated.Title != "New Title" {
			t.Errorf("Title = %q, want %q", updated.Title, "New Title")
		}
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
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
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
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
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
	if err := repo.EditPlan(t.Context(), plan.ID, repository.PlanEdit{Title: plan.Title, Create: readings}); err != nil {
		t.Fatalf("EditPlan: %v", err)
	}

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

		if rec.Code != http.StatusFound {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusFound)
		}
		if got := rec.Header().Get("Location"); got != "/plans" {
			t.Errorf("Location = %q, want %q", got, "/plans")
		}

		// Verify updates in DB
		updatedPlan, err := repo.PlanWithReadings(t.Context(), user.ID, plan.ID)
		if err != nil {
			t.Fatalf("PlanWithReadings: %v", err)
		}

		if updatedPlan.Title != "Updated Title" {
			t.Errorf("Title = %q, want %q", updatedPlan.Title, "Updated Title")
		}
		if len(updatedPlan.Readings) != 2 {
			t.Errorf("len(Readings) = %d, want 2", len(updatedPlan.Readings))
		}

		// Verify readings
		foundUpdated := false
		foundNew := false

		for _, r := range updatedPlan.Readings {
			if r.ID == readings[0].ID {
				if r.Content != "Updated Reading 1" {
					t.Errorf("Content = %q, want %q", r.Content, "Updated Reading 1")
				}
				if r.DateType != model.DateTypeDay {
					t.Errorf("DateType should be preserved on update: got %q, want %q", r.DateType, model.DateTypeDay)
				}
				foundUpdated = true
			} else if r.Content == "Reading 3" {
				if got := r.Date.Format("2006-01-02"); got != "2025-01-03" {
					t.Errorf("Date = %s, want 2025-01-03", got)
				}
				if r.DateType != model.DateTypeDay {
					t.Errorf("DateType should be set on new reading: got %q, want %q", r.DateType, model.DateTypeDay)
				}
				foundNew = true
			} else if r.ID == readings[1].ID {
				t.Error("Reading 2 should have been deleted")
			}
		}

		if !foundUpdated {
			t.Error("Existing reading was not updated")
		}
		if !foundNew {
			t.Error("New reading was not created")
		}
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
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
		}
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
// does not fail the test, so it is safe to call while polling.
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
