// Package model defines the core domain types used by the readwillbe server.
package model

import "time"

// Plan is a collection of [Reading]s owned by a [User].
type Plan struct {
	ID        uint       `gorm:"primarykey"`
	CreatedAt time.Time  `gorm:"autoCreateTime"`
	UpdatedAt *time.Time `gorm:"autoUpdateTime"`
	// DeletedAt marks a soft-deleted row; the repository hides those rows.
	DeletedAt    *time.Time `gorm:"index"`
	Title        string
	UserID       uint
	User         User
	Readings     []Reading
	Status       string `gorm:"default:'active'"`
	ErrorMessage string
}

// IsComplete reports whether the plan has at least one reading and every
// reading is in StatusCompleted.
func (p Plan) IsComplete() bool {
	if len(p.Readings) == 0 {
		return false
	}
	for _, r := range p.Readings {
		if r.Status != StatusCompleted {
			return false
		}
	}
	return true
}
