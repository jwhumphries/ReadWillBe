package repository

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/model"
)

// Rows used to embed gorm.Model, whose DeletedAt made Delete a soft delete.
// The models no longer import gorm, so Open has to keep that behaviour.

// assertSoftDeleted checks that the row with id is kept with deleted_at set
// and that ordinary queries no longer see it.
func assertSoftDeleted(t *testing.T, repo *Repo, row any, id uint) {
	t.Helper()
	var deletedAt *time.Time
	if err := repo.db.Unscoped().Model(row).Where("id = ?", id).Select("deleted_at").Scan(&deletedAt).Error; err != nil {
		t.Fatalf("select deleted_at of %T %d: %v", row, id, err)
	}
	if deletedAt == nil {
		t.Errorf("%T %d is kept with deleted_at set: deleted_at = nil", row, id)
	}

	var count int64
	if err := repo.db.Model(row).Where("id = ?", id).Count(&count).Error; err != nil {
		t.Fatalf("count %T %d: %v", row, id, err)
	}
	if count != 0 {
		t.Errorf("%T %d is hidden from Count: count = %d", row, id, count)
	}
	if err := mapErr(repo.db.First(row, id).Error); !errors.Is(err, ErrNotFound) {
		t.Errorf("%T %d is hidden from First: error = %v, want ErrNotFound", row, id, err)
	}
}

func TestDeletePlanIsSoft(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	kept := createPlan(t, repo, user, "Proverbs")

	if err := repo.DeletePlan(ctx, user.ID, plan.ID); err != nil {
		t.Fatalf("DeletePlan: %v", err)
	}

	assertSoftDeleted(t, repo, &model.Plan{}, plan.ID)
	plans, err := repo.PlansForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("PlansForUser: %v", err)
	}
	if len(plans) != 1 {
		t.Fatalf("Find skips the deleted plan: len(plans) = %d, want 1", len(plans))
	}
	if plans[0].ID != kept.ID {
		t.Errorf("plans[0].ID = %d, want %d", plans[0].ID, kept.ID)
	}
	owner, err := repo.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if len(owner.Plans) != 1 {
		t.Fatalf("Preload skips the deleted plan: len(Plans) = %d, want 1", len(owner.Plans))
	}
	if owner.Plans[0].ID != kept.ID {
		t.Errorf("Plans[0].ID = %d, want %d", owner.Plans[0].ID, kept.ID)
	}
}

func TestDeleteReadingIsSoft(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	gone := createReading(t, repo, plan, "Psalm 1", time.Now())
	kept := createReading(t, repo, plan, "Psalm 2", time.Now())

	if err := repo.DeleteReading(ctx, plan.ID, gone.ID); err != nil {
		t.Fatalf("DeleteReading: %v", err)
	}

	assertSoftDeleted(t, repo, &model.Reading{}, gone.ID)
	got, err := repo.PlanWithReadings(ctx, user.ID, plan.ID)
	if err != nil {
		t.Fatalf("PlanWithReadings: %v", err)
	}
	if len(got.Readings) != 1 {
		t.Fatalf("Preload skips the deleted reading: len(Readings) = %d, want 1", len(got.Readings))
	}
	if got.Readings[0].ID != kept.ID {
		t.Errorf("Readings[0].ID = %d, want %d", got.Readings[0].ID, kept.ID)
	}
	unfinished, err := repo.UnfinishedReadings(ctx, user.ID)
	if err != nil {
		t.Fatalf("UnfinishedReadings: %v", err)
	}
	if len(unfinished) != 1 {
		t.Fatalf("Find skips the deleted reading: len(unfinished) = %d, want 1", len(unfinished))
	}
	if unfinished[0].ID != kept.ID {
		t.Errorf("unfinished[0].ID = %d, want %d", unfinished[0].ID, kept.ID)
	}
}

func TestRemoveSubscriptionIsSoft(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	if err := repo.UpdateNotificationSettings(ctx, user.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil); err != nil {
		t.Fatalf("UpdateNotificationSettings: %v", err)
	}
	gone := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}
	if err := repo.SaveSubscription(ctx, gone); err != nil {
		t.Fatalf("SaveSubscription(a): %v", err)
	}
	if err := repo.SaveSubscription(ctx, &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/b"}); err != nil {
		t.Fatalf("SaveSubscription(b): %v", err)
	}

	if err := repo.RemoveSubscription(ctx, user.ID, gone.Endpoint); err != nil {
		t.Fatalf("RemoveSubscription: %v", err)
	}

	assertSoftDeleted(t, repo, &model.PushSubscription{}, gone.ID)
	count, err := repo.SubscriptionCount(ctx, user.ID)
	if err != nil {
		t.Fatalf("SubscriptionCount: %v", err)
	}
	if count != 1 {
		t.Errorf("SubscriptionCount = %d, want 1", count)
	}
	want := []string{"https://push.example/b"}
	if got := subscriptionEndpoints(t, repo, "07:00")[user.ID]; !slices.Equal(got, want) {
		t.Errorf("UsersToNotify does not preload the deleted subscription: endpoints = %v, want %v", got, want)
	}
}

func TestDeletedUserIsHidden(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	if err := repo.db.Delete(&model.User{}, user.ID).Error; err != nil {
		t.Fatalf("Delete: %v", err)
	}

	assertSoftDeleted(t, repo, &model.User{}, user.ID)
	if _, err := repo.UserByEmail(ctx, "reader@example.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByEmail error = %v, want ErrNotFound", err)
	}
	if _, err := repo.UserByID(ctx, user.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByID error = %v, want ErrNotFound", err)
	}
	taken, err := repo.EmailTaken(ctx, "reader@example.com")
	if err != nil {
		t.Fatalf("EmailTaken: %v", err)
	}
	if taken {
		t.Error("EmailTaken = true, want false")
	}
}

func TestUpdatesSkipDeletedRows(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	reading := createReading(t, repo, plan, "Psalm 1", time.Now())
	if err := repo.DeleteReading(ctx, plan.ID, reading.ID); err != nil {
		t.Fatalf("DeleteReading: %v", err)
	}
	if err := repo.DeletePlan(ctx, user.ID, plan.ID); err != nil {
		t.Fatalf("DeletePlan: %v", err)
	}
	if err := repo.db.Delete(&model.User{}, user.ID).Error; err != nil {
		t.Fatalf("Delete user: %v", err)
	}

	if err := repo.RenamePlan(ctx, user.ID, plan.ID, "Renamed"); !errors.Is(err, ErrNotFound) {
		t.Errorf("RenamePlan error = %v, want ErrNotFound", err)
	}
	if err := repo.CompleteReading(ctx, user.ID, reading.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("CompleteReading error = %v, want ErrNotFound", err)
	}
	if err := repo.FailPlanImport(ctx, plan.ID, "late failure"); err != nil {
		t.Fatalf("FailPlanImport: %v", err)
	}
	if err := repo.UpdateNotificationSettings(ctx, user.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil); err != nil {
		t.Fatalf("UpdateNotificationSettings: %v", err)
	}

	var storedPlan model.Plan
	if err := repo.db.Unscoped().First(&storedPlan, plan.ID).Error; err != nil {
		t.Fatalf("First plan: %v", err)
	}
	if storedPlan.Title != "Psalms" {
		t.Errorf("Title = %q, want %q", storedPlan.Title, "Psalms")
	}
	if storedPlan.Status != "active" {
		t.Errorf("Status = %q, want %q", storedPlan.Status, "active")
	}
	if storedPlan.ErrorMessage != "" {
		t.Errorf("ErrorMessage = %q, want empty", storedPlan.ErrorMessage)
	}
	var storedReading model.Reading
	if err := repo.db.Unscoped().First(&storedReading, reading.ID).Error; err != nil {
		t.Fatalf("First reading: %v", err)
	}
	if storedReading.Status != model.StatusPending {
		t.Errorf("reading Status = %q, want %q", storedReading.Status, model.StatusPending)
	}
	var storedUser model.User
	if err := repo.db.Unscoped().First(&storedUser, user.ID).Error; err != nil {
		t.Fatalf("First user: %v", err)
	}
	if storedUser.NotificationsEnabled {
		t.Error("NotificationsEnabled = true, want false")
	}
}
