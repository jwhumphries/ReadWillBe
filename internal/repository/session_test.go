package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"readwillbe/internal/auth"
	"readwillbe/internal/model"
)

func setupSessionDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Session{}))
	return db
}

func TestSessionLifecycle(t *testing.T) {
	db := setupSessionDB(t)

	token, err := CreateSession(db, 7, time.Hour)
	require.NoError(t, err)

	var stored model.Session
	require.NoError(t, db.First(&stored).Error)
	assert.Equal(t, auth.HashToken(token), stored.TokenHash, "only the token hash is stored")
	assert.NotEqual(t, token, stored.TokenHash)

	got, err := GetSessionByToken(db, token)
	require.NoError(t, err)
	assert.Equal(t, uint(7), got.UserID)

	_, err = GetSessionByToken(db, "not-a-token")
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	require.NoError(t, SaveSessionDraft(db, got.ID, `{"Title":"x"}`))
	got, err = GetSessionByToken(db, token)
	require.NoError(t, err)
	assert.Empty(t, got.Draft, "the per-request lookup does not load the draft")
	draft, err := GetSessionDraft(db, got.ID)
	require.NoError(t, err)
	assert.JSONEq(t, `{"Title":"x"}`, draft)

	require.NoError(t, DeleteSession(db, token))
	_, err = GetSessionByToken(db, token)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestExpiredSessionIsRejectedAndPurged(t *testing.T) {
	db := setupSessionDB(t)

	expired, err := CreateSession(db, 1, -time.Minute)
	require.NoError(t, err)
	live, err := CreateSession(db, 1, time.Hour)
	require.NoError(t, err)

	_, err = GetSessionByToken(db, expired)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	require.NoError(t, PurgeExpiredSessions(db))
	var count int64
	require.NoError(t, db.Model(&model.Session{}).Count(&count).Error)
	assert.Equal(t, int64(1), count)

	_, err = GetSessionByToken(db, live)
	assert.NoError(t, err)
}

func TestDeleteUserSessions(t *testing.T) {
	db := setupSessionDB(t)

	_, err := CreateSession(db, 1, time.Hour)
	require.NoError(t, err)
	_, err = CreateSession(db, 1, time.Hour)
	require.NoError(t, err)
	other, err := CreateSession(db, 2, time.Hour)
	require.NoError(t, err)

	require.NoError(t, DeleteUserSessions(db, 1))

	var count int64
	require.NoError(t, db.Model(&model.Session{}).Count(&count).Error)
	assert.Equal(t, int64(1), count)
	_, err = GetSessionByToken(db, other)
	assert.NoError(t, err)
}

func TestExtendSessionMovesExpiryButNotForExpiredSessions(t *testing.T) {
	db := setupSessionDB(t)
	token, err := CreateSession(db, 7, time.Hour)
	require.NoError(t, err)
	sess, err := GetSessionByToken(db, token)
	require.NoError(t, err)

	later := time.Now().Add(48 * time.Hour)
	require.NoError(t, ExtendSession(db, sess.ID, later))
	got, err := GetSessionByToken(db, token)
	require.NoError(t, err)
	assert.WithinDuration(t, later, got.ExpiresAt, time.Second)

	require.NoError(t, db.Model(&model.Session{}).Where("id = ?", sess.ID).
		Update("expires_at", time.Now().Add(-time.Minute)).Error)
	require.NoError(t, ExtendSession(db, sess.ID, later))
	_, err = GetSessionByToken(db, token)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound, "an expired session is not revived")
}
