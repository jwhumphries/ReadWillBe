package repository

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"readwillbe/internal/auth"
	"readwillbe/internal/model"
)

// CreateSession stores a session for userID lasting duration and returns the
// raw token for the cookie.
func CreateSession(db *gorm.DB, userID uint, duration time.Duration) (string, error) {
	token := auth.NewToken()
	session := model.Session{
		TokenHash: auth.HashToken(token),
		UserID:    userID,
		ExpiresAt: time.Now().Add(duration),
	}
	if err := db.Create(&session).Error; err != nil {
		return "", fmt.Errorf("creating session: %w", err)
	}
	return token, nil
}

// GetSessionByToken returns the unexpired session for a raw token, or
// [gorm.ErrRecordNotFound]. Draft is left empty; load it with
// [GetSessionDraft] where it is needed.
func GetSessionByToken(db *gorm.DB, token string) (model.Session, error) {
	var session model.Session
	err := db.Omit("draft").Where("token_hash = ? AND expires_at > ?", auth.HashToken(token), time.Now()).
		First(&session).Error
	return session, err
}

// ExtendSession moves an unexpired session's expiry to expiresAt.
func ExtendSession(db *gorm.DB, sessionID uint, expiresAt time.Time) error {
	return db.Model(&model.Session{}).
		Where("id = ? AND expires_at > ?", sessionID, time.Now()).
		Update("expires_at", expiresAt).Error
}

// DeleteSession removes the session for a raw token.
func DeleteSession(db *gorm.DB, token string) error {
	return db.Where("token_hash = ?", auth.HashToken(token)).Delete(&model.Session{}).Error
}

// DeleteUserSessions removes every session belonging to userID.
func DeleteUserSessions(db *gorm.DB, userID uint) error {
	return db.Where("user_id = ?", userID).Delete(&model.Session{}).Error
}

// PurgeExpiredSessions deletes sessions past their expiry.
func PurgeExpiredSessions(db *gorm.DB) error {
	return db.Where("expires_at <= ?", time.Now()).Delete(&model.Session{}).Error
}

// GetSessionDraft returns the draft plan JSON stored on a session.
func GetSessionDraft(db *gorm.DB, sessionID uint) (string, error) {
	var session model.Session
	if err := db.Select("draft").Where("id = ?", sessionID).First(&session).Error; err != nil {
		return "", fmt.Errorf("getting session draft: %w", err)
	}
	return session.Draft, nil
}

// SaveSessionDraft stores the draft plan JSON on a session.
func SaveSessionDraft(db *gorm.DB, sessionID uint, draft string) error {
	return db.Model(&model.Session{}).Where("id = ?", sessionID).Update("draft", draft).Error
}
