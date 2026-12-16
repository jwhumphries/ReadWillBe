package model

import "time"

// User is an account that owns plans and receives notifications.
type User struct {
	ID        uint       `gorm:"primarykey"`
	CreatedAt time.Time  `gorm:"autoCreateTime"`
	UpdatedAt *time.Time `gorm:"autoUpdateTime"`
	// DeletedAt marks a soft-deleted row; the repository hides those rows.
	DeletedAt            *time.Time `gorm:"index"`
	Name                 string
	Email                string `gorm:"uniqueIndex"`
	Password             string
	Plans                []Plan
	PushSubscriptions    []PushSubscription
	NotificationsEnabled bool
	NotificationTime     string

	// Email notifications (in addition to push)
	EmailNotificationsEnabled bool   `gorm:"default:false"`
	NotificationEmail         string // Empty = use user's primary Email
	// EmailNotificationTime is when the daily digest is emailed ("HH:MM", server
	// local time), scheduled independently of the push NotificationTime.
	EmailNotificationTime string
}

// IsSet reports whether the user has a non-empty email address, used as a
// proxy for "logged in" in template code.
func (u User) IsSet() bool {
	return u.Email != ""
}

// GetNotificationEmail returns the dedicated notification email if set,
// falling back to the primary user email.
func (u User) GetNotificationEmail() string {
	if u.NotificationEmail != "" {
		return u.NotificationEmail
	}
	return u.Email
}
