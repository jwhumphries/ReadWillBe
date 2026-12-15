package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/jwhumphries/readwillbe/internal/model"
)

// SubscriptionCount counts userID's push subscriptions.
func (r *Repo) SubscriptionCount(ctx context.Context, userID uint) (int64, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.PushSubscription{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("count push subscriptions: %w", err)
	}
	return count, nil
}

// SaveSubscription stores sub, keyed by its endpoint. An endpoint already on
// file, live or unsubscribed, is taken over by sub's user with sub's keys:
// the browser that just subscribed owns it now, so notifications must stop
// going to whichever account held it before.
func (r *Repo) SaveSubscription(ctx context.Context, sub *model.PushSubscription) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing model.PushSubscription
		err := tx.Unscoped().Where("endpoint = ?", sub.Endpoint).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(sub).Error
		}
		if err != nil {
			return err
		}
		existing.UserID = sub.UserID
		existing.P256DH = sub.P256DH
		existing.Auth = sub.Auth
		existing.DeletedAt = nil
		if err := tx.Unscoped().Save(&existing).Error; err != nil {
			return err
		}
		*sub = existing
		return nil
	})
	if err != nil {
		return fmt.Errorf("save push subscription: %w", mapErr(err))
	}
	return nil
}

// RemoveSubscription deletes userID's subscription for endpoint, if any.
func (r *Repo) RemoveSubscription(ctx context.Context, userID uint, endpoint string) error {
	err := r.db.WithContext(ctx).Where("user_id = ? AND endpoint = ?", userID, endpoint).Delete(&model.PushSubscription{}).Error
	if err != nil {
		return fmt.Errorf("remove push subscription: %w", err)
	}
	return nil
}

// RemoveAllSubscriptions deletes all of userID's subscriptions.
func (r *Repo) RemoveAllSubscriptions(ctx context.Context, userID uint) error {
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&model.PushSubscription{}).Error; err != nil {
		return fmt.Errorf("remove push subscriptions: %w", err)
	}
	return nil
}

// DeleteSubscription deletes the subscription with the given ID.
func (r *Repo) DeleteSubscription(ctx context.Context, id uint) error {
	if err := r.db.WithContext(ctx).Delete(&model.PushSubscription{}, id).Error; err != nil {
		return fmt.Errorf("delete push subscription: %w", err)
	}
	return nil
}

// UsersToNotify returns the users whose push or email notification is set
// for clock ("HH:MM"), with their push subscriptions.
func (r *Repo) UsersToNotify(ctx context.Context, clock string) ([]model.User, error) {
	var users []model.User
	err := r.db.WithContext(ctx).Preload("PushSubscriptions").
		Where("(notifications_enabled = ? AND notification_time = ?) OR (email_notifications_enabled = ? AND email_notification_time = ?)",
			true, clock, true, clock).
		Find(&users).Error
	if err != nil {
		return nil, fmt.Errorf("list users to notify: %w", err)
	}
	return users, nil
}
