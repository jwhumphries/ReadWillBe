package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func TestUserLookups(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")

	byID, err := repo.UserByID(ctx, user.ID)
	require.NoError(t, err)
	assert.Equal(t, user.Email, byID.Email)
	require.Len(t, byID.Plans, 1, "UserByID loads the user's plans")
	assert.Equal(t, plan.Title, byID.Plans[0].Title)

	byEmail, err := repo.UserByEmail(ctx, "reader@example.com")
	require.NoError(t, err)
	assert.Equal(t, user.ID, byEmail.ID)

	_, err = repo.UserByID(ctx, 9999)
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = repo.UserByEmail(ctx, "nobody@example.com")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestEmailTaken(t *testing.T) {
	repo := testRepo(t)
	createUser(t, repo, "reader@example.com")

	taken, err := repo.EmailTaken(t.Context(), "reader@example.com")
	require.NoError(t, err)
	assert.True(t, taken)

	taken, err = repo.EmailTaken(t.Context(), "nobody@example.com")
	require.NoError(t, err)
	assert.False(t, taken)
}

func TestCreateUserWithTakenEmailIsConflict(t *testing.T) {
	repo := testRepo(t)
	createUser(t, repo, "reader@example.com")

	err := repo.CreateUser(t.Context(), &model.User{Email: "reader@example.com"})
	assert.ErrorIs(t, err, ErrConflict)
}

func TestUpdateNotificationSettingsWritesOnlyTheGivenGroups(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	require.NoError(t, repo.UpdateNotificationSettings(ctx, user.ID,
		&PushSettings{Enabled: true, Time: "07:30"},
		&EmailSettings{Enabled: true, Address: "digest@example.com", Time: "18:00"}))

	require.NoError(t, repo.UpdateNotificationSettings(ctx, user.ID, &PushSettings{Time: "08:00"}, nil))

	got, err := repo.UserByID(ctx, user.ID)
	require.NoError(t, err)
	assert.False(t, got.NotificationsEnabled)
	assert.Equal(t, "08:00", got.NotificationTime)
	assert.True(t, got.EmailNotificationsEnabled, "the email group is left alone")
	assert.Equal(t, "digest@example.com", got.NotificationEmail)
	assert.Equal(t, "18:00", got.EmailNotificationTime)
	assert.Equal(t, "Test User", got.Name)
	assert.Equal(t, "hash", got.Password)
}

func TestResetPasswordSignsTheUserOutEverywhere(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	other := createUser(t, repo, "other@example.com")
	token, err := repo.CreateSession(ctx, user.ID, time.Hour)
	require.NoError(t, err)
	otherToken, err := repo.CreateSession(ctx, other.ID, time.Hour)
	require.NoError(t, err)

	require.NoError(t, repo.ResetPassword(ctx, user.ID, "new-hash"))

	got, err := repo.UserByID(ctx, user.ID)
	require.NoError(t, err)
	assert.Equal(t, "new-hash", got.Password)
	_, err = repo.SessionByToken(ctx, token)
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = repo.SessionByToken(ctx, otherToken)
	assert.NoError(t, err, "other users stay signed in")
}
