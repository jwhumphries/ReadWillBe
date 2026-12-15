package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jwhumphries/readwillbe/internal/auth"
	"github.com/jwhumphries/readwillbe/internal/model"
)

func TestSessionLifecycle(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()

	token, err := repo.CreateSession(ctx, 7, time.Hour)
	require.NoError(t, err)

	var stored model.Session
	require.NoError(t, repo.db.First(&stored).Error)
	assert.Equal(t, auth.HashToken(token), stored.TokenHash, "only the token hash is stored")
	assert.NotEqual(t, token, stored.TokenHash)

	got, err := repo.SessionByToken(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, uint(7), got.UserID)

	_, err = repo.SessionByToken(ctx, "not-a-token")
	assert.ErrorIs(t, err, ErrNotFound)

	require.NoError(t, repo.SaveSessionDraft(ctx, got.ID, `{"Title":"x"}`))
	got, err = repo.SessionByToken(ctx, token)
	require.NoError(t, err)
	assert.Empty(t, got.Draft, "the per-request lookup does not load the draft")
	draft, err := repo.SessionDraft(ctx, got.ID)
	require.NoError(t, err)
	assert.JSONEq(t, `{"Title":"x"}`, draft)

	require.NoError(t, repo.DeleteSession(ctx, token))
	_, err = repo.SessionByToken(ctx, token)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestSessionDraftOfMissingSessionIsNotFound(t *testing.T) {
	_, err := testRepo(t).SessionDraft(t.Context(), 42)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestExpiredSessionIsRejectedAndPurged(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()

	expired, err := repo.CreateSession(ctx, 1, -time.Minute)
	require.NoError(t, err)
	live, err := repo.CreateSession(ctx, 1, time.Hour)
	require.NoError(t, err)

	_, err = repo.SessionByToken(ctx, expired)
	assert.ErrorIs(t, err, ErrNotFound)

	require.NoError(t, repo.PurgeExpiredSessions(ctx))
	var count int64
	require.NoError(t, repo.db.Model(&model.Session{}).Count(&count).Error)
	assert.Equal(t, int64(1), count)

	_, err = repo.SessionByToken(ctx, live)
	assert.NoError(t, err)
}

func TestExtendSessionMovesExpiryButNotForExpiredSessions(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	token, err := repo.CreateSession(ctx, 7, time.Hour)
	require.NoError(t, err)
	sess, err := repo.SessionByToken(ctx, token)
	require.NoError(t, err)

	later := time.Now().Add(48 * time.Hour)
	require.NoError(t, repo.ExtendSession(ctx, sess.ID, later))
	got, err := repo.SessionByToken(ctx, token)
	require.NoError(t, err)
	assert.WithinDuration(t, later, got.ExpiresAt, time.Second)

	require.NoError(t, repo.ExtendSession(ctx, sess.ID, time.Now().Add(-time.Minute)))
	require.NoError(t, repo.ExtendSession(ctx, sess.ID, later))
	_, err = repo.SessionByToken(ctx, token)
	assert.ErrorIs(t, err, ErrNotFound, "an expired session is not revived")
}
