package model

import "time"

// PushSubscription stores the browser-supplied data needed to deliver Web Push
// notifications to a user's device.
type PushSubscription struct {
	ID        uint `gorm:"primarykey"`
	CreatedAt time.Time
	UpdatedAt time.Time
	// DeletedAt marks a soft-deleted row; the repository hides those rows.
	DeletedAt *time.Time `gorm:"index"`
	UserID    uint       `gorm:"index"`
	Endpoint  string     `gorm:"uniqueIndex"`
	P256DH    string
	Auth      string
}
