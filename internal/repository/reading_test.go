package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func TestGetDashboardReadings(t *testing.T) {
	repo := testRepo(t)
	user := createUser(t, repo, "dashboard@example.com")
	plan := createPlan(t, repo, user, "Test Plan")

	now := time.Now()
	// Create past reading (overdue)
	pastReading := createReading(t, repo, plan, "Past Reading", now.AddDate(0, 0, -2))
	// Create today's reading (active)
	todayReading := createReading(t, repo, plan, "Today Reading", now)
	// Create future reading (not active, not overdue) - should be filtered out
	futureReading := createReading(t, repo, plan, "Future Reading", now.AddDate(0, 0, 5))
	// Create completed reading (should be filtered out)
	completedReading := createReading(t, repo, plan, "Completed Reading", now.AddDate(0, 0, -1))
	completedReading.Status = model.StatusCompleted
	repo.db.Save(completedReading)

	readings, err := repo.DashboardReadings(t.Context(), user.ID)
	require.NoError(t, err)

	assert.Len(t, readings, 2)

	ids := make(map[uint]bool)
	for _, r := range readings {
		ids[r.ID] = true
	}
	assert.True(t, ids[pastReading.ID], "Past reading should be included")
	assert.True(t, ids[todayReading.ID], "Today reading should be included")
	assert.False(t, ids[futureReading.ID], "Future reading should be excluded")
	assert.False(t, ids[completedReading.ID], "Completed reading should be excluded")
}

func TestGetActiveReadingsCount(t *testing.T) {
	repo := testRepo(t)
	user := createUser(t, repo, "active@example.com")
	plan := createPlan(t, repo, user, "Test Plan")

	now := time.Now()

	// Active today
	createReading(t, repo, plan, "Active 1", now)

	// Active today but different time
	createReading(t, repo, plan, "Active 2", now)

	// Past (not active today)
	createReading(t, repo, plan, "Past", now.AddDate(0, 0, -2))

	// Future (not active today)
	createReading(t, repo, plan, "Future", now.AddDate(0, 0, 2))

	count, err := repo.ActiveReadingsCount(t.Context(), user.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)
}

func TestGetActiveReadings(t *testing.T) {
	repo := testRepo(t)
	user := createUser(t, repo, "active_list@example.com")
	plan := createPlan(t, repo, user, "Test Plan")

	now := time.Now()
	createReading(t, repo, plan, "Active 1", now)
	createReading(t, repo, plan, "Active 2", now)
	createReading(t, repo, plan, "Past", now.AddDate(0, 0, -2))

	readings, err := repo.ActiveReadings(t.Context(), user.ID, 0)
	require.NoError(t, err)
	assert.Len(t, readings, 2)

	// Test limit
	readingsLimit, err := repo.ActiveReadings(t.Context(), user.ID, 1)
	require.NoError(t, err)
	assert.Len(t, readingsLimit, 1)
}

func TestGetWeeklyCompletedReadingsCount(t *testing.T) {
	repo := testRepo(t)
	user := createUser(t, repo, "weekly@example.com")
	plan := createPlan(t, repo, user, "Test Plan")

	now := time.Now()

	// Completed this week
	r1 := createReading(t, repo, plan, "Completed 1", now)
	r1.Status = model.StatusCompleted
	completedAt1 := now
	r1.CompletedAt = &completedAt1
	repo.db.Save(r1)

	// Completed but last week
	// Use -14 days to be safely outside the current week regardless of day of week
	r2 := createReading(t, repo, plan, "Completed 2", now.AddDate(0, 0, -14))
	r2.Status = model.StatusCompleted
	completedAt2 := now.AddDate(0, 0, -14)
	r2.CompletedAt = &completedAt2
	repo.db.Save(r2)

	// Pending
	createReading(t, repo, plan, "Pending", now)

	count, err := repo.WeeklyCompletedCount(t.Context(), user.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
}

func TestGetMonthlyCompletedReadingsCount(t *testing.T) {
	repo := testRepo(t)
	user := createUser(t, repo, "monthly@example.com")
	plan := createPlan(t, repo, user, "Test Plan")

	now := time.Now()

	// Completed this month
	r1 := createReading(t, repo, plan, "Completed 1", now)
	r1.Status = model.StatusCompleted
	completedAt1 := now
	r1.CompletedAt = &completedAt1
	repo.db.Save(r1)

	// Completed but last month
	r2 := createReading(t, repo, plan, "Completed 2", now.AddDate(0, -2, 0))
	r2.Status = model.StatusCompleted
	completedAt2 := now.AddDate(0, -2, 0)
	r2.CompletedAt = &completedAt2
	repo.db.Save(r2)

	// Pending
	createReading(t, repo, plan, "Pending", now)

	count, err := repo.MonthlyCompletedCount(t.Context(), user.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
}

func TestDateHelpers(t *testing.T) {
	// Fixed date: Monday Jan 1 2024
	fixedDate := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

	startDay := getStartOfDay(fixedDate)
	assert.Equal(t, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), startDay)

	endDay := getEndOfDay(fixedDate)
	assert.Equal(t, time.Date(2024, 1, 1, 23, 59, 59, 999999999, time.UTC), endDay)

	// Jan 1 2024 is Monday. Start of week is Jan 1.
	startWeek := getStartOfWeek(fixedDate)
	assert.Equal(t, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), startWeek)

	// End of week is Sunday Jan 7.
	endWeek := getEndOfWeek(fixedDate)
	assert.Equal(t, time.Date(2024, 1, 7, 23, 59, 59, 999999999, time.UTC), endWeek)

	startMonth := getStartOfMonth(fixedDate)
	assert.Equal(t, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), startMonth)

	endMonth := getEndOfMonth(fixedDate)
	assert.Equal(t, time.Date(2024, 1, 31, 23, 59, 59, 999999999, time.UTC), endMonth)
}

// A deleted plan's readings must drop out of every reading query, not only
// the dashboard, or notifications name a plan the user no longer has.
func TestReadingsOfDeletedPlansAreExcluded(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Deleted")
	pending := createReading(t, repo, plan, "Pending", time.Now())
	done := createReading(t, repo, plan, "Done", time.Now())
	require.NoError(t, repo.CompleteReading(ctx, user.ID, done.ID))
	require.NoError(t, repo.DeletePlan(ctx, user.ID, plan.ID))

	dashboard, err := repo.DashboardReadings(ctx, user.ID)
	require.NoError(t, err)
	assert.Empty(t, dashboard)

	active, err := repo.ActiveReadings(ctx, user.ID, 0)
	require.NoError(t, err)
	assert.Empty(t, active)

	activeCount, err := repo.ActiveReadingsCount(ctx, user.ID)
	require.NoError(t, err)
	assert.Zero(t, activeCount)

	unfinished, err := repo.UnfinishedReadings(ctx, user.ID)
	require.NoError(t, err)
	assert.Empty(t, unfinished)

	completed, err := repo.CompletedReadings(ctx, user.ID)
	require.NoError(t, err)
	assert.Empty(t, completed, "history leaves out deleted plans")

	weekly, err := repo.WeeklyCompletedCount(ctx, user.ID)
	require.NoError(t, err)
	assert.Zero(t, weekly)

	monthly, err := repo.MonthlyCompletedCount(ctx, user.ID)
	require.NoError(t, err)
	assert.Zero(t, monthly)

	assert.ErrorIs(t, repo.CompleteReading(ctx, user.ID, pending.ID), ErrNotFound)
}
