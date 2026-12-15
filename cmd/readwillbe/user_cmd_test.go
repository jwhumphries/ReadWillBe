package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jwhumphries/readwillbe/internal/handlers"
	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/repository"
)

func TestSetPassword(t *testing.T) {
	repo := setupTestRepo(t)
	hasher := newTestHasher()
	user := createTestUser(t, repo, "me@example.com", "old-password-123")
	token, err := repo.CreateSession(t.Context(), user.ID, mw.SessionDuration)
	require.NoError(t, err)

	require.NoError(t, setPassword(t.Context(), repo, hasher, "me@example.com", strings.NewReader("new-password-456\n")))

	updated, err := repo.UserByID(t.Context(), user.ID)
	require.NoError(t, err)
	assert.True(t, hasher.Verify("new-password-456", updated.Password))
	assert.False(t, hasher.Verify("old-password-123", updated.Password))

	_, err = repo.SessionByToken(t.Context(), token)
	assert.ErrorIs(t, err, repository.ErrNotFound, "setting a password signs the user out everywhere")
}

func TestSetPasswordWithoutTrailingNewline(t *testing.T) {
	repo := setupTestRepo(t)
	hasher := newTestHasher()
	user := createTestUser(t, repo, "me@example.com", "old-password-123")

	require.NoError(t, setPassword(t.Context(), repo, hasher, "me@example.com", strings.NewReader("new-password-456\r\n")))

	updated, err := repo.UserByID(t.Context(), user.ID)
	require.NoError(t, err)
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
			err := setPassword(t.Context(), repo, newTestHasher(), tc.email, strings.NewReader(tc.input))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}
