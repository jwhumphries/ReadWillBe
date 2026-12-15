package handlers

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

func createTestPlan(t *testing.T, db *gorm.DB, user *model.User, title string) *model.Plan {
	t.Helper()
	plan := &model.Plan{
		Title:  title,
		UserID: user.ID,
		Status: "active",
	}

	err := db.Create(plan).Error
	require.NoError(t, err)

	return plan
}

func createTestReading(t *testing.T, db *gorm.DB, plan *model.Plan, content string, date time.Time) *model.Reading {
	t.Helper()
	reading := &model.Reading{
		PlanID:   plan.ID,
		Content:  content,
		Date:     date,
		DateType: model.DateTypeDay,
		Status:   model.StatusPending,
	}

	err := db.Create(reading).Error
	require.NoError(t, err)

	return reading
}
