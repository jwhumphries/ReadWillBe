package repository

import (
	"path/filepath"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"readwillbe/internal/model"
)

func testRepo(t *testing.T) *Repo {
	t.Helper()
	repo, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, repo.Close()) })
	return repo
}

func TestOpenMigratesSchema(t *testing.T) {
	repo := testRepo(t)
	for _, table := range []string{"users", "plans", "readings", "push_subscriptions", "sessions"} {
		assert.True(t, repo.db.Migrator().HasTable(table), table)
	}
}

func TestOpenCreatesDatabaseDirectory(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "sub", "test.db"))
	require.NoError(t, err)
	require.NoError(t, repo.Close())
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
	require.NoError(t, err)
	require.NoError(t, legacy.AutoMigrate(&legacyUser{}))
	require.NoError(t, legacy.Create(&legacyUser{Email: "reader@example.com", NotificationTime: "07:30", EmailNotificationsEnabled: true}).Error)
	sqlDB, err := legacy.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	repo, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, repo.Close()) })

	var user model.User
	require.NoError(t, repo.db.First(&user, "email = ?", "reader@example.com").Error)
	assert.Equal(t, "07:30", user.EmailNotificationTime)
}

// The backfill runs only when the column is first added; later startups must
// leave a user's chosen email time alone.
func TestOpenDoesNotOverwriteEmailTimeOnLaterRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	repo, err := Open(path)
	require.NoError(t, err)
	user := &model.User{Email: "reader@example.com", NotificationTime: "07:30", EmailNotificationTime: "18:00"}
	require.NoError(t, repo.db.Create(user).Error)
	require.NoError(t, repo.Close())

	repo, err = Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, repo.Close()) })

	var reloaded model.User
	require.NoError(t, repo.db.First(&reloaded, user.ID).Error)
	assert.Equal(t, "18:00", reloaded.EmailNotificationTime)
}

// Rows used to embed gorm.Model, whose DeletedAt made Delete a soft delete.
// The models no longer import gorm, so Open has to keep that behaviour.
func TestDeleteIsSoftAndHidesTheRow(t *testing.T) {
	repo := testRepo(t)
	user := model.User{Email: "reader@example.com"}
	require.NoError(t, repo.db.Create(&user).Error)

	require.NoError(t, repo.db.Delete(&user).Error)

	var visible int64
	require.NoError(t, repo.db.Model(&model.User{}).Count(&visible).Error)
	assert.Zero(t, visible, "a deleted row is hidden from queries")

	var stored model.User
	require.NoError(t, repo.db.Unscoped().First(&stored, user.ID).Error)
	assert.NotNil(t, stored.DeletedAt, "the row is kept with deleted_at set")
}
