package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	require.NoError(t, repo.CreatePlan(ctx, plan, readings))

	got, err := repo.PlanWithReadings(ctx, user.ID, plan.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", got.Status, "the column default applies")
	assert.Len(t, got.Readings, 2)
	assert.Equal(t, model.StatusPending, got.Readings[0].Status)
}

func TestPlansForUserAreOwnedAndSortedByTitle(t *testing.T) {
	repo := testRepo(t)
	user := createUser(t, repo, "reader@example.com")
	other := createUser(t, repo, "other@example.com")
	createPlan(t, repo, user, "Psalms")
	createPlan(t, repo, user, "Genesis")
	createPlan(t, repo, other, "Exodus")

	plans, err := repo.PlansForUser(t.Context(), user.ID)
	require.NoError(t, err)
	require.Len(t, plans, 2)
	assert.Equal(t, "Genesis", plans[0].Title)
	assert.Equal(t, "Psalms", plans[1].Title)
}

func TestPlanForUserIsNotFoundForAnotherUser(t *testing.T) {
	repo := testRepo(t)
	user := createUser(t, repo, "reader@example.com")
	other := createUser(t, repo, "other@example.com")
	plan := createPlan(t, repo, user, "Psalms")

	_, err := repo.PlanForUser(t.Context(), other.ID, plan.ID)
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = repo.PlanWithReadings(t.Context(), other.ID, plan.ID)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestRenameAndDeletePlan(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	other := createUser(t, repo, "other@example.com")
	plan := createPlan(t, repo, user, "Psalms")

	assert.ErrorIs(t, repo.RenamePlan(ctx, other.ID, plan.ID, "Mine"), ErrNotFound)
	require.NoError(t, repo.RenamePlan(ctx, user.ID, plan.ID, "Proverbs"))
	got, err := repo.PlanForUser(ctx, user.ID, plan.ID)
	require.NoError(t, err)
	assert.Equal(t, "Proverbs", got.Title)

	assert.ErrorIs(t, repo.DeletePlan(ctx, other.ID, plan.ID), ErrNotFound)
	require.NoError(t, repo.DeletePlan(ctx, user.ID, plan.ID))
	_, err = repo.PlanForUser(ctx, user.ID, plan.ID)
	assert.ErrorIs(t, err, ErrNotFound)
	assert.ErrorIs(t, repo.DeletePlan(ctx, user.ID, plan.ID), ErrNotFound, "a deleted plan cannot be deleted again")

	owner, err := repo.UserByID(ctx, user.ID)
	require.NoError(t, err)
	assert.Empty(t, owner.Plans, "deleted plans are not preloaded")
}

func TestFinishAndFailPlanImport(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := &model.Plan{Title: "Upload", UserID: user.ID, Status: "processing"}
	require.NoError(t, repo.CreatePlan(ctx, plan, nil))

	readings := []model.Reading{{Content: "Genesis 1", Date: time.Now(), DateType: model.DateTypeDay}}
	require.NoError(t, repo.FinishPlanImport(ctx, plan.ID, readings))
	got, err := repo.PlanWithReadings(ctx, user.ID, plan.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", got.Status)
	assert.Len(t, got.Readings, 1)

	require.NoError(t, repo.FailPlanImport(ctx, plan.ID, "bad CSV"))
	got, err = repo.PlanForUser(ctx, user.ID, plan.ID)
	require.NoError(t, err)
	assert.Equal(t, "failed", got.Status)
	assert.Equal(t, "bad CSV", got.ErrorMessage)
	assert.Equal(t, "Upload", got.Title)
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
	require.NoError(t, repo.EditPlan(ctx, plan.ID, PlanEdit{
		Title:  "Psalms, edited",
		Update: []model.Reading{*keep},
		Create: []model.Reading{{Content: "Psalm 3", Date: time.Now(), DateType: model.DateTypeDay}},
		Delete: []uint{drop.ID},
	}))

	got, err := repo.PlanWithReadings(ctx, user.ID, plan.ID)
	require.NoError(t, err)
	assert.Equal(t, "Psalms, edited", got.Title)
	require.Len(t, got.Readings, 2)
	assert.Equal(t, keep.ID, got.Readings[0].ID)
	assert.Equal(t, "Psalm 1 (edited)", got.Readings[0].Content)
	assert.Equal(t, model.DateTypeWeek, got.Readings[0].DateType)
	assert.Equal(t, "Psalm 3", got.Readings[1].Content)
}

func TestDeleteReading(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	other := createPlan(t, repo, user, "Proverbs")
	reading := createReading(t, repo, plan, "Psalm 1", time.Now())

	assert.ErrorIs(t, repo.DeleteReading(ctx, other.ID, reading.ID), ErrNotFound)
	require.NoError(t, repo.DeleteReading(ctx, plan.ID, reading.ID))
	assert.ErrorIs(t, repo.DeleteReading(ctx, plan.ID, reading.ID), ErrNotFound)

	got, err := repo.PlanWithReadings(ctx, user.ID, plan.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Readings)
}

func TestReadingStatusChanges(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	other := createUser(t, repo, "other@example.com")
	plan := createPlan(t, repo, user, "Psalms")
	reading := createReading(t, repo, plan, "Psalm 1", time.Now())

	assert.ErrorIs(t, repo.CompleteReading(ctx, other.ID, reading.ID), ErrNotFound)
	assert.ErrorIs(t, repo.CompleteReading(ctx, user.ID, 9999), ErrNotFound)

	require.NoError(t, repo.CompleteReading(ctx, user.ID, reading.ID))
	completed, err := repo.CompletedReadings(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, completed, 1)
	assert.NotNil(t, completed[0].CompletedAt)
	assert.Equal(t, "Psalms", completed[0].Plan.Title)

	require.NoError(t, repo.UncompleteReading(ctx, user.ID, reading.ID))
	completed, err = repo.CompletedReadings(ctx, user.ID)
	require.NoError(t, err)
	assert.Empty(t, completed)

	require.NoError(t, repo.UpdateReadingContent(ctx, user.ID, reading.ID, "Psalm 1:1"))
	unfinished, err := repo.UnfinishedReadings(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, unfinished, 1)
	assert.Equal(t, "Psalm 1:1", unfinished[0].Content)
	assert.Nil(t, unfinished[0].CompletedAt)
}
