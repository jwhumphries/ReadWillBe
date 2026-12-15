package main

import (
	"testing"
	"time"

	"readwillbe/internal/auth"
	"readwillbe/internal/model"

	"github.com/alexedwards/argon2id"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// newTestHasher returns a hasher with the cheapest argon2id parameters, so
// creating test users does not dominate test time.
func newTestHasher() *auth.Hasher {
	return auth.NewHasher(&argon2id.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32})
}

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := openEmptyTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Plan{}, &model.Reading{}, &model.PushSubscription{}, &model.Session{}))
	return db
}

func createTestUser(t *testing.T, db *gorm.DB, email string, password string) *model.User {
	t.Helper()
	hash, err := newTestHasher().Hash(password)
	require.NoError(t, err)

	user := &model.User{
		Name:      "Test User",
		Email:     email,
		Password:  hash,
		CreatedAt: time.Now(),
	}

	err = db.Create(user).Error
	require.NoError(t, err)

	return user
}
