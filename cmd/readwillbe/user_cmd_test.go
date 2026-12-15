package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"readwillbe/internal/handlers"
	mw "readwillbe/internal/middleware"
	"readwillbe/internal/model"
	"readwillbe/internal/repository"
)

func TestSetPassword(t *testing.T) {
	repo := setupTestRepo(t)
	hasher := newTestHasher()
	user := createTestUser(t, repo, "me@example.com", "old-password-123")
	_, err := repository.CreateSession(repo.DB(), user.ID, mw.SessionDuration)
	require.NoError(t, err)

	require.NoError(t, setPassword(repo, hasher, "me@example.com", strings.NewReader("new-password-456\n")))

	var updated model.User
	require.NoError(t, repo.DB().First(&updated, user.ID).Error)
	assert.True(t, hasher.Verify("new-password-456", updated.Password))
	assert.False(t, hasher.Verify("old-password-123", updated.Password))

	var sessions int64
	require.NoError(t, repo.DB().Model(&model.Session{}).Count(&sessions).Error)
	assert.Zero(t, sessions, "setting a password signs the user out everywhere")
}

func TestSetPasswordWithoutTrailingNewline(t *testing.T) {
	repo := setupTestRepo(t)
	hasher := newTestHasher()
	user := createTestUser(t, repo, "me@example.com", "old-password-123")

	require.NoError(t, setPassword(repo, hasher, "me@example.com", strings.NewReader("new-password-456\r\n")))

	var updated model.User
	require.NoError(t, repo.DB().First(&updated, user.ID).Error)
	assert.True(t, hasher.Verify("new-password-456", updated.Password))
}

func TestSetPasswordRejects(t *testing.T) {
	repo := setupTestRepo(t)
	createTestUser(t, repo, "me@example.com", "old-password-123")

	tests := map[string]struct {
		email, input, want string
	}{
		"unknown user": {"nobody@example.com", "new-password-456\n", "no user"},
		"too short":    {"me@example.com", "short\n", "between"},
		"empty stdin":  {"me@example.com", "", "between"},
		"too long":     {"me@example.com", strings.Repeat("a", handlers.MaxPasswordLength+1), "between"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := setPassword(repo, newTestHasher(), tc.email, strings.NewReader(tc.input))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}
