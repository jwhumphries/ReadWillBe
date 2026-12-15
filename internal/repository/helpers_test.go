package repository

import (
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func createUser(t *testing.T, repo *Repo, email string) *model.User {
	t.Helper()
	user := &model.User{Name: "Test User", Email: email, Password: "hash"}
	if err := repo.CreateUser(t.Context(), user); err != nil {
		t.Fatalf("CreateUser(%q): %v", email, err)
	}
	return user
}

func createPlan(t *testing.T, repo *Repo, user *model.User, title string) *model.Plan {
	t.Helper()
	plan := &model.Plan{Title: title, UserID: user.ID, Status: "active"}
	if err := repo.CreatePlan(t.Context(), plan, nil); err != nil {
		t.Fatalf("CreatePlan(%q): %v", title, err)
	}
	return plan
}

func createReading(t *testing.T, repo *Repo, plan *model.Plan, content string, date time.Time) *model.Reading {
	t.Helper()
	readings := []model.Reading{{Content: content, Date: date, DateType: model.DateTypeDay, Status: model.StatusPending}}
	if err := repo.EditPlan(t.Context(), plan.ID, PlanEdit{Title: plan.Title, Create: readings}); err != nil {
		t.Fatalf("EditPlan creating %q: %v", content, err)
	}
	return &readings[0]
}
