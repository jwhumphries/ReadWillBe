package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func createUser(t *testing.T, repo *Repo, email string) *model.User {
	t.Helper()
	user := &model.User{Name: "Test User", Email: email, Password: "hash"}
	require.NoError(t, repo.CreateUser(t.Context(), user))
	return user
}

func createPlan(t *testing.T, repo *Repo, user *model.User, title string) *model.Plan {
	t.Helper()
	plan := &model.Plan{Title: title, UserID: user.ID, Status: "active"}
	require.NoError(t, repo.CreatePlan(t.Context(), plan, nil))
	return plan
}

func createReading(t *testing.T, repo *Repo, plan *model.Plan, content string, date time.Time) *model.Reading {
	t.Helper()
	readings := []model.Reading{{Content: content, Date: date, DateType: model.DateTypeDay, Status: model.StatusPending}}
	require.NoError(t, repo.EditPlan(t.Context(), plan.ID, PlanEdit{Title: plan.Title, Create: readings}))
	return &readings[0]
}
