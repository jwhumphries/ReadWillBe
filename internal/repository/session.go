package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jwhumphries/readwillbe/internal/auth"
	"github.com/jwhumphries/readwillbe/internal/model"
)

// CreateSession stores a session for userID lasting duration and returns the
// raw token for the cookie.
func (r *Repo) CreateSession(ctx context.Context, userID uint, duration time.Duration) (string, error) {
	token := auth.NewToken()
	session := model.Session{
		TokenHash: auth.HashToken(token),
		UserID:    userID,
		ExpiresAt: time.Now().Add(duration),
	}
	if err := r.db.WithContext(ctx).Create(&session).Error; err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	return token, nil
}

// SessionByToken returns the unexpired session for a raw token, or
// ErrNotFound.
func (r *Repo) SessionByToken(ctx context.Context, token string) (model.Session, error) {
	var session model.Session
	err := r.db.WithContext(ctx).
		Where("token_hash = ? AND expires_at > ?", auth.HashToken(token), time.Now()).
		First(&session).Error
	if err != nil {
		return model.Session{}, fmt.Errorf("find session: %w", mapErr(err))
	}
	return session, nil
}

// ExtendSession moves an unexpired session's expiry to expiresAt.
func (r *Repo) ExtendSession(ctx context.Context, sessionID uint, expiresAt time.Time) error {
	err := r.db.WithContext(ctx).Model(&model.Session{}).
		Where("id = ? AND expires_at > ?", sessionID, time.Now()).
		Update("expires_at", expiresAt).Error
	if err != nil {
		return fmt.Errorf("extend session: %w", err)
	}
	return nil
}

// DeleteSession removes the session for a raw token.
func (r *Repo) DeleteSession(ctx context.Context, token string) error {
	if err := r.db.WithContext(ctx).Where("token_hash = ?", auth.HashToken(token)).Delete(&model.Session{}).Error; err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// PurgeExpiredSessions deletes sessions past their expiry.
func (r *Repo) PurgeExpiredSessions(ctx context.Context) error {
	if err := r.db.WithContext(ctx).Where("expires_at <= ?", time.Now()).Delete(&model.Session{}).Error; err != nil {
		return fmt.Errorf("purge expired sessions: %w", err)
	}
	return nil
}
