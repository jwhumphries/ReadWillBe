package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/jwhumphries/readwillbe/internal/model"
)

// UserByID returns the user with the given ID, with their plans, or ErrNotFound.
func (r *Repo) UserByID(ctx context.Context, id uint) (model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Preload("Plans").First(&user, "id = ?", id).Error; err != nil {
		return model.User{}, fmt.Errorf("find user: %w", mapErr(err))
	}
	return user, nil
}

// UserByEmail returns the user with the given email, or ErrNotFound.
func (r *Repo) UserByEmail(ctx context.Context, email string) (model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).First(&user, "email = ?", email).Error; err != nil {
		return model.User{}, fmt.Errorf("find user by email: %w", mapErr(err))
	}
	return user, nil
}

// EmailTaken reports whether a user already has the given email.
func (r *Repo) EmailTaken(ctx context.Context, email string) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.User{}).Where("email = ?", email).Count(&count).Error; err != nil {
		return false, fmt.Errorf("count users by email: %w", err)
	}
	return count > 0, nil
}

// CreateUser stores user and sets its ID. It returns ErrConflict when the
// email is already registered.
func (r *Repo) CreateUser(ctx context.Context, user *model.User) error {
	if err := r.db.WithContext(ctx).Create(user).Error; err != nil {
		return fmt.Errorf("create user: %w", mapErr(err))
	}
	return nil
}

// PushSettings are the push notification fields of a user.
type PushSettings struct {
	Enabled bool
	Time    string
}

// EmailSettings are the email notification fields of a user.
type EmailSettings struct {
	Enabled bool
	Address string
	Time    string
}

// UpdateNotificationSettings writes the settings groups that are not nil and
// leaves every other column of the user alone.
func (r *Repo) UpdateNotificationSettings(ctx context.Context, userID uint, push *PushSettings, email *EmailSettings) error {
	updates := map[string]any{}
	if push != nil {
		updates["notifications_enabled"] = push.Enabled
		updates["notification_time"] = push.Time
	}
	if email != nil {
		updates["email_notifications_enabled"] = email.Enabled
		updates["notification_email"] = email.Address
		updates["email_notification_time"] = email.Time
	}
	if len(updates) == 0 {
		return nil
	}
	if err := r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(updates).Error; err != nil {
		return fmt.Errorf("update notification settings: %w", err)
	}
	return nil
}

// ResetPassword stores a new password hash for the user and deletes all of
// their sessions, signing them out everywhere.
func (r *Repo) ResetPassword(ctx context.Context, userID uint, hash string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", userID).Update("password", hash).Error; err != nil {
			return fmt.Errorf("update password: %w", err)
		}
		if err := tx.Where("user_id = ?", userID).Delete(&model.Session{}).Error; err != nil {
			return fmt.Errorf("delete sessions: %w", err)
		}
		return nil
	})
}
