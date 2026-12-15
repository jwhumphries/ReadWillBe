package repository

import (
	"testing"

	"github.com/stretchr/testify/require"

	"readwillbe/internal/model"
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
	require.NoError(t, repo.db.Create(plan).Error)
	return plan
}
