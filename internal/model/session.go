package model

import "time"

// Session is a signed-in browser session. The cookie holds the raw token and
// the row holds its SHA-256, so a leaked database cannot be replayed.
type Session struct {
	ID        uint      `gorm:"primarykey"`
	TokenHash string    `gorm:"uniqueIndex;not null"`
	UserID    uint      `gorm:"index;not null"`
	ExpiresAt time.Time `gorm:"index;not null"`
	CreatedAt time.Time
	// Draft is the in-progress manual plan for this session, as JSON.
	Draft string
}
