package repository

import (
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func testRepo(t *testing.T) *Repo {
	t.Helper()
	repo, err := Open(":memory:", discardLogger())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return repo
}

func TestOpenMigratesSchema(t *testing.T) {
	repo := testRepo(t)
	for _, table := range []string{"users", "plans", "readings", "push_subscriptions", "sessions"} {
		if !repo.db.Migrator().HasTable(table) {
			t.Errorf("table %s is missing", table)
		}
	}
}

func TestOpenCreatesDatabaseDirectory(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "sub", "test.db"), discardLogger())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := repo.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// legacyUser is the users table as it stood before email had its own time.
type legacyUser struct {
	ID                        uint `gorm:"primaryKey"`
	Email                     string
	NotificationTime          string
	EmailNotificationsEnabled bool
}

func (legacyUser) TableName() string { return "users" }

// Existing users were emailed at their single notification time; adding a
// separate email time must not silently stop their digests.
func TestOpenBackfillsEmailTimeFromNotificationTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := gorm.Open(gormlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	if err := legacy.AutoMigrate(&legacyUser{}); err != nil {
		t.Fatalf("AutoMigrate: %v", err)
	}
	if err := legacy.Create(&legacyUser{Email: "reader@example.com", NotificationTime: "07:30", EmailNotificationsEnabled: true}).Error; err != nil {
		t.Fatalf("Create: %v", err)
	}
	sqlDB, err := legacy.DB()
	if err != nil {
		t.Fatalf("DB: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("Close legacy: %v", err)
	}

	repo, err := Open(path, discardLogger())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	var user model.User
	if err := repo.db.First(&user, "email = ?", "reader@example.com").Error; err != nil {
		t.Fatalf("First: %v", err)
	}
	if user.EmailNotificationTime != "07:30" {
		t.Errorf("EmailNotificationTime = %q, want %q", user.EmailNotificationTime, "07:30")
	}
}

// The backfill runs only when the column is first added; later startups must
// leave a user's chosen email time alone.
func TestOpenDoesNotOverwriteEmailTimeOnLaterRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	repo, err := Open(path, discardLogger())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	user := &model.User{Email: "reader@example.com", NotificationTime: "07:30", EmailNotificationTime: "18:00"}
	if err := repo.db.Create(user).Error; err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	repo, err = Open(path, discardLogger())
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	var reloaded model.User
	if err := repo.db.First(&reloaded, user.ID).Error; err != nil {
		t.Fatalf("First: %v", err)
	}
	if reloaded.EmailNotificationTime != "18:00" {
		t.Errorf("EmailNotificationTime = %q, want %q", reloaded.EmailNotificationTime, "18:00")
	}
}

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }
