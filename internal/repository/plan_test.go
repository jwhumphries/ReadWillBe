package repository

import (
	"errors"
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func TestCreatePlanStoresItsReadings(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")

	plan := &model.Plan{Title: "Psalms", UserID: user.ID}
	readings := []model.Reading{
		{Content: "Psalm 1", Date: time.Now(), DateType: model.DateTypeDay},
		{Content: "Psalm 2", Date: time.Now(), DateType: model.DateTypeDay},
	}
	if err := repo.CreatePlan(ctx, plan, readings); err != nil {
		t.Fatalf("CreatePlan: %v", err)
	}

	got, err := repo.PlanWithReadings(ctx, user.ID, plan.ID)
	if err != nil {
		t.Fatalf("PlanWithReadings: %v", err)
	}
	if got.Status != "active" {
		t.Errorf("the column default applies: Status = %q, want %q", got.Status, "active")
	}
	if len(got.Readings) != 2 {
		t.Fatalf("len(Readings) = %d, want 2", len(got.Readings))
	}
	if got.Readings[0].Status != model.StatusPending {
		t.Errorf("Readings[0].Status = %q, want %q", got.Readings[0].Status, model.StatusPending)
	}
}

func TestPlansForUserAreOwnedAndSortedByTitle(t *testing.T) {
	repo := testRepo(t)
	user := createUser(t, repo, "reader@example.com")
	other := createUser(t, repo, "other@example.com")
	createPlan(t, repo, user, "Psalms")
	createPlan(t, repo, user, "Genesis")
	createPlan(t, repo, other, "Exodus")

	plans, err := repo.PlansForUser(t.Context(), user.ID)
	if err != nil {
		t.Fatalf("PlansForUser: %v", err)
	}
	if len(plans) != 2 {
		t.Fatalf("len(plans) = %d, want 2", len(plans))
	}
	if plans[0].Title != "Genesis" {
		t.Errorf("plans[0].Title = %q, want %q", plans[0].Title, "Genesis")
	}
	if plans[1].Title != "Psalms" {
		t.Errorf("plans[1].Title = %q, want %q", plans[1].Title, "Psalms")
	}
}

func TestPlanForUserIsNotFoundForAnotherUser(t *testing.T) {
	repo := testRepo(t)
	user := createUser(t, repo, "reader@example.com")
	other := createUser(t, repo, "other@example.com")
	plan := createPlan(t, repo, user, "Psalms")

	if _, err := repo.PlanForUser(t.Context(), other.ID, plan.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("PlanForUser error = %v, want ErrNotFound", err)
	}
	if _, err := repo.PlanWithReadings(t.Context(), other.ID, plan.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("PlanWithReadings error = %v, want ErrNotFound", err)
	}
}

func TestRenameAndDeletePlan(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	other := createUser(t, repo, "other@example.com")
	plan := createPlan(t, repo, user, "Psalms")

	if err := repo.RenamePlan(ctx, other.ID, plan.ID, "Mine"); !errors.Is(err, ErrNotFound) {
		t.Errorf("RenamePlan by another user error = %v, want ErrNotFound", err)
	}
	if err := repo.RenamePlan(ctx, user.ID, plan.ID, "Proverbs"); err != nil {
		t.Fatalf("RenamePlan: %v", err)
	}
	got, err := repo.PlanForUser(ctx, user.ID, plan.ID)
	if err != nil {
		t.Fatalf("PlanForUser: %v", err)
	}
	if got.Title != "Proverbs" {
		t.Errorf("Title = %q, want %q", got.Title, "Proverbs")
	}

	if err := repo.DeletePlan(ctx, other.ID, plan.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeletePlan by another user error = %v, want ErrNotFound", err)
	}
	if err := repo.DeletePlan(ctx, user.ID, plan.ID); err != nil {
		t.Fatalf("DeletePlan: %v", err)
	}
	if _, err := repo.PlanForUser(ctx, user.ID, plan.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("PlanForUser after delete error = %v, want ErrNotFound", err)
	}
	if err := repo.DeletePlan(ctx, user.ID, plan.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a deleted plan cannot be deleted again: error = %v, want ErrNotFound", err)
	}

	owner, err := repo.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if len(owner.Plans) != 0 {
		t.Errorf("deleted plans are not preloaded: got %d plans", len(owner.Plans))
	}
}

func TestFinishAndFailPlanImport(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := &model.Plan{Title: "Upload", UserID: user.ID, Status: "processing"}
	if err := repo.CreatePlan(ctx, plan, nil); err != nil {
		t.Fatalf("CreatePlan: %v", err)
	}

	readings := []model.Reading{{Content: "Genesis 1", Date: time.Now(), DateType: model.DateTypeDay}}
	if err := repo.FinishPlanImport(ctx, plan.ID, readings); err != nil {
		t.Fatalf("FinishPlanImport: %v", err)
	}
	got, err := repo.PlanWithReadings(ctx, user.ID, plan.ID)
	if err != nil {
		t.Fatalf("PlanWithReadings: %v", err)
	}
	if got.Status != "active" {
		t.Errorf("Status = %q, want %q", got.Status, "active")
	}
	if len(got.Readings) != 1 {
		t.Errorf("len(Readings) = %d, want 1", len(got.Readings))
	}

	if err := repo.FailPlanImport(ctx, plan.ID, "bad CSV"); err != nil {
		t.Fatalf("FailPlanImport: %v", err)
	}
	got, err = repo.PlanForUser(ctx, user.ID, plan.ID)
	if err != nil {
		t.Fatalf("PlanForUser: %v", err)
	}
	if got.Status != "failed" {
		t.Errorf("Status = %q, want %q", got.Status, "failed")
	}
	if got.ErrorMessage != "bad CSV" {
		t.Errorf("ErrorMessage = %q, want %q", got.ErrorMessage, "bad CSV")
	}
	if got.Title != "Upload" {
		t.Errorf("Title = %q, want %q", got.Title, "Upload")
	}
}

func TestEditPlanUpdatesCreatesAndDeletesReadings(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	keep := createReading(t, repo, plan, "Psalm 1", time.Now())
	drop := createReading(t, repo, plan, "Psalm 2", time.Now())

	keep.Content = "Psalm 1 (edited)"
	keep.DateType = model.DateTypeWeek
	if err := repo.EditPlan(ctx, plan.ID, PlanEdit{
		Title:  "Psalms, edited",
		Update: []model.Reading{*keep},
		Create: []model.Reading{{Content: "Psalm 3", Date: time.Now(), DateType: model.DateTypeDay}},
		Delete: []uint{drop.ID},
	}); err != nil {
		t.Fatalf("EditPlan: %v", err)
	}

	got, err := repo.PlanWithReadings(ctx, user.ID, plan.ID)
	if err != nil {
		t.Fatalf("PlanWithReadings: %v", err)
	}
	if got.Title != "Psalms, edited" {
		t.Errorf("Title = %q, want %q", got.Title, "Psalms, edited")
	}
	if len(got.Readings) != 2 {
		t.Fatalf("len(Readings) = %d, want 2", len(got.Readings))
	}
	if got.Readings[0].ID != keep.ID {
		t.Errorf("Readings[0].ID = %d, want %d", got.Readings[0].ID, keep.ID)
	}
	if got.Readings[0].Content != "Psalm 1 (edited)" {
		t.Errorf("Readings[0].Content = %q, want %q", got.Readings[0].Content, "Psalm 1 (edited)")
	}
	if got.Readings[0].DateType != model.DateTypeWeek {
		t.Errorf("Readings[0].DateType = %q, want %q", got.Readings[0].DateType, model.DateTypeWeek)
	}
	if got.Readings[1].Content != "Psalm 3" {
		t.Errorf("Readings[1].Content = %q, want %q", got.Readings[1].Content, "Psalm 3")
	}
}

func TestDeleteReading(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	other := createPlan(t, repo, user, "Proverbs")
	reading := createReading(t, repo, plan, "Psalm 1", time.Now())

	if err := repo.DeleteReading(ctx, other.ID, reading.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteReading from another plan error = %v, want ErrNotFound", err)
	}
	if err := repo.DeleteReading(ctx, plan.ID, reading.ID); err != nil {
		t.Fatalf("DeleteReading: %v", err)
	}
	if err := repo.DeleteReading(ctx, plan.ID, reading.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteReading again error = %v, want ErrNotFound", err)
	}

	got, err := repo.PlanWithReadings(ctx, user.ID, plan.ID)
	if err != nil {
		t.Fatalf("PlanWithReadings: %v", err)
	}
	if len(got.Readings) != 0 {
		t.Errorf("len(Readings) = %d, want 0", len(got.Readings))
	}
}

func TestReadingStatusChanges(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	other := createUser(t, repo, "other@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	reading := createReading(t, repo, plan, "Psalm 1", time.Now())

	if err := repo.CompleteReading(ctx, other.ID, reading.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("CompleteReading by another user error = %v, want ErrNotFound", err)
	}
	if err := repo.CompleteReading(ctx, user.ID, 9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("CompleteReading(9999) error = %v, want ErrNotFound", err)
	}

	if err := repo.CompleteReading(ctx, user.ID, reading.ID); err != nil {
		t.Fatalf("CompleteReading: %v", err)
	}
	completed, err := repo.CompletedReadings(ctx, user.ID)
	if err != nil {
		t.Fatalf("CompletedReadings: %v", err)
	}
	if len(completed) != 1 {
		t.Fatalf("len(completed) = %d, want 1", len(completed))
	}
	if completed[0].CompletedAt == nil {
		t.Error("CompletedAt = nil, want it set")
	}
	if completed[0].Plan.Title != "Psalms" {
		t.Errorf("Plan.Title = %q, want %q", completed[0].Plan.Title, "Psalms")
	}

	if err := repo.UncompleteReading(ctx, user.ID, reading.ID); err != nil {
		t.Fatalf("UncompleteReading: %v", err)
	}
	completed, err = repo.CompletedReadings(ctx, user.ID)
	if err != nil {
		t.Fatalf("CompletedReadings: %v", err)
	}
	if len(completed) != 0 {
		t.Errorf("len(completed) = %d, want 0", len(completed))
	}

	if err := repo.UpdateReadingContent(ctx, user.ID, reading.ID, "Psalm 1:1"); err != nil {
		t.Fatalf("UpdateReadingContent: %v", err)
	}
	unfinished, err := repo.UnfinishedReadings(ctx, user.ID)
	if err != nil {
		t.Fatalf("UnfinishedReadings: %v", err)
	}
	if len(unfinished) != 1 {
		t.Fatalf("len(unfinished) = %d, want 1", len(unfinished))
	}
	if unfinished[0].Content != "Psalm 1:1" {
		t.Errorf("Content = %q, want %q", unfinished[0].Content, "Psalm 1:1")
	}
	if unfinished[0].CompletedAt != nil {
		t.Errorf("CompletedAt = %v, want nil", unfinished[0].CompletedAt)
	}
}
