package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jwhumphries/readwillbe/internal/model"
)

// Rows used to embed gorm.Model, whose DeletedAt made Delete a soft delete.
// The models no longer import gorm, so Open has to keep that behaviour.

// assertSoftDeleted checks that the row with id is kept with deleted_at set
// and that ordinary queries no longer see it.
func assertSoftDeleted(t *testing.T, repo *Repo, row any, id uint) {
	t.Helper()
	var deletedAt *time.Time
	require.NoError(t, repo.db.Unscoped().Model(row).Where("id = ?", id).Select("deleted_at").Scan(&deletedAt).Error)
	assert.NotNil(t, deletedAt, "%T %d is kept with deleted_at set", row, id)

	var count int64
	require.NoError(t, repo.db.Model(row).Where("id = ?", id).Count(&count).Error)
	assert.Zero(t, count, "%T %d is hidden from Count", row, id)
	assert.ErrorIs(t, mapErr(repo.db.First(row, id).Error), ErrNotFound, "%T %d is hidden from First", row, id)
}

func TestDeletePlanIsSoft(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	kept := createPlan(t, repo, user, "Proverbs")

	require.NoError(t, repo.DeletePlan(ctx, user.ID, plan.ID))

	assertSoftDeleted(t, repo, &model.Plan{}, plan.ID)
	plans, err := repo.PlansForUser(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, plans, 1, "Find skips the deleted plan")
	assert.Equal(t, kept.ID, plans[0].ID)
	owner, err := repo.UserByID(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, owner.Plans, 1, "Preload skips the deleted plan")
	assert.Equal(t, kept.ID, owner.Plans[0].ID)
}

func TestDeleteReadingIsSoft(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	gone := createReading(t, repo, plan, "Psalm 1", time.Now())
	kept := createReading(t, repo, plan, "Psalm 2", time.Now())

	require.NoError(t, repo.DeleteReading(ctx, plan.ID, gone.ID))

	assertSoftDeleted(t, repo, &model.Reading{}, gone.ID)
	got, err := repo.PlanWithReadings(ctx, user.ID, plan.ID)
	require.NoError(t, err)
	require.Len(t, got.Readings, 1, "Preload skips the deleted reading")
	assert.Equal(t, kept.ID, got.Readings[0].ID)
	unfinished, err := repo.UnfinishedReadings(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, unfinished, 1, "Find skips the deleted reading")
	assert.Equal(t, kept.ID, unfinished[0].ID)
}

func TestRemoveSubscriptionIsSoft(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	require.NoError(t, repo.UpdateNotificationSettings(ctx, user.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil))
	gone := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}
	require.NoError(t, repo.SaveSubscription(ctx, gone))
	require.NoError(t, repo.SaveSubscription(ctx, &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/b"}))

	require.NoError(t, repo.RemoveSubscription(ctx, user.ID, gone.Endpoint))

	assertSoftDeleted(t, repo, &model.PushSubscription{}, gone.ID)
	count, err := repo.SubscriptionCount(ctx, user.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	assert.Equal(t, []string{"https://push.example/b"}, subscriptionEndpoints(t, repo, "07:00")[user.ID],
		"UsersToNotify does not preload the deleted subscription")
}

func TestDeletedUserIsHidden(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	require.NoError(t, repo.db.Delete(&model.User{}, user.ID).Error)

	assertSoftDeleted(t, repo, &model.User{}, user.ID)
	_, err := repo.UserByEmail(ctx, "reader@example.com")
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = repo.UserByID(ctx, user.ID)
	assert.ErrorIs(t, err, ErrNotFound)
	taken, err := repo.EmailTaken(ctx, "reader@example.com")
	require.NoError(t, err)
	assert.False(t, taken)
}

func TestUpdatesSkipDeletedRows(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	reading := createReading(t, repo, plan, "Psalm 1", time.Now())
	require.NoError(t, repo.DeleteReading(ctx, plan.ID, reading.ID))
	require.NoError(t, repo.DeletePlan(ctx, user.ID, plan.ID))
	require.NoError(t, repo.db.Delete(&model.User{}, user.ID).Error)

	assert.ErrorIs(t, repo.RenamePlan(ctx, user.ID, plan.ID, "Renamed"), ErrNotFound)
	assert.ErrorIs(t, repo.CompleteReading(ctx, user.ID, reading.ID), ErrNotFound)
	require.NoError(t, repo.FailPlanImport(ctx, plan.ID, "late failure"))
	require.NoError(t, repo.UpdateNotificationSettings(ctx, user.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil))

	var storedPlan model.Plan
	require.NoError(t, repo.db.Unscoped().First(&storedPlan, plan.ID).Error)
	assert.Equal(t, "Psalms", storedPlan.Title)
	assert.Equal(t, "active", storedPlan.Status)
	assert.Empty(t, storedPlan.ErrorMessage)
	var storedReading model.Reading
	require.NoError(t, repo.db.Unscoped().First(&storedReading, reading.ID).Error)
	assert.Equal(t, model.StatusPending, storedReading.Status)
	var storedUser model.User
	require.NoError(t, repo.db.Unscoped().First(&storedUser, user.ID).Error)
	assert.False(t, storedUser.NotificationsEnabled)
}
