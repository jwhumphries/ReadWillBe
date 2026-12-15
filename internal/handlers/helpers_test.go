package handlers

import (
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/auth"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"

	"github.com/alexedwards/argon2id"
	"github.com/stretchr/testify/require"
)

// newTestHasher returns a hasher with the cheapest argon2id parameters, so
// creating test users does not dominate test time.
func newTestHasher() *auth.Hasher {
	return auth.NewHasher(&argon2id.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32})
}

func createTestUser(t *testing.T, repo *repository.Repo, email string, password string) *model.User {
	t.Helper()
	hash, err := newTestHasher().Hash(password)
	require.NoError(t, err)

	user := &model.User{
		Name:      "Test User",
		Email:     email,
		Password:  hash,
		CreatedAt: time.Now(),
	}

	require.NoError(t, repo.CreateUser(t.Context(), user))

	return user
}

func createTestPlan(t *testing.T, repo *repository.Repo, user *model.User, title string) *model.Plan {
	t.Helper()
	plan := &model.Plan{
		Title:  title,
		UserID: user.ID,
		Status: "active",
	}

	require.NoError(t, repo.CreatePlan(t.Context(), plan, nil))

	return plan
}

func createTestReading(t *testing.T, repo *repository.Repo, plan *model.Plan, content string, date time.Time) *model.Reading {
	t.Helper()
	readings := []model.Reading{{Content: content, Date: date, DateType: model.DateTypeDay, Status: model.StatusPending}}
	require.NoError(t, repo.EditPlan(t.Context(), plan.ID, repository.PlanEdit{Title: plan.Title, Create: readings}))
	return &readings[0]
}
