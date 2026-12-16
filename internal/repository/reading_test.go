package repository

import (
	"errors"
	"testing"
	"time"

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
	if err != nil {
		t.Fatalf("DashboardReadings: %v", err)
	}

	if len(readings) != 2 {
		t.Errorf("len(readings) = %d, want 2", len(readings))
	}

	ids := make(map[uint]bool)
	for _, r := range readings {
		ids[r.ID] = true
	}
	if !ids[pastReading.ID] {
		t.Error("Past reading should be included")
	}
	if !ids[todayReading.ID] {
		t.Error("Today reading should be included")
	}
	if ids[futureReading.ID] {
		t.Error("Future reading should be excluded")
	}
	if ids[completedReading.ID] {
		t.Error("Completed reading should be excluded")
	}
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
	if err != nil {
		t.Fatalf("ActiveReadingsCount: %v", err)
	}
	if count != 2 {
		t.Errorf("ActiveReadingsCount = %d, want 2", count)
	}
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
	if err != nil {
		t.Fatalf("ActiveReadings: %v", err)
	}
	if len(readings) != 2 {
		t.Errorf("len(ActiveReadings) = %d, want 2", len(readings))
	}

	// Test limit
	readingsLimit, err := repo.ActiveReadings(t.Context(), user.ID, 1)
	if err != nil {
		t.Fatalf("ActiveReadings(limit 1): %v", err)
	}
	if len(readingsLimit) != 1 {
		t.Errorf("len(ActiveReadings(limit 1)) = %d, want 1", len(readingsLimit))
	}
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
	if err != nil {
		t.Fatalf("WeeklyCompletedCount: %v", err)
	}
	if count != 1 {
		t.Errorf("WeeklyCompletedCount = %d, want 1", count)
	}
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
	if err != nil {
		t.Fatalf("MonthlyCompletedCount: %v", err)
	}
	if count != 1 {
		t.Errorf("MonthlyCompletedCount = %d, want 1", count)
	}
}

func TestDateHelpers(t *testing.T) {
	// Fixed date: Monday Jan 1 2024
	fixedDate := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		got  time.Time
		want time.Time
	}{
		{"getStartOfDay", getStartOfDay(fixedDate), time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
		{"getEndOfDay", getEndOfDay(fixedDate), time.Date(2024, 1, 1, 23, 59, 59, 999999999, time.UTC)},
		// Jan 1 2024 is Monday. Start of week is Jan 1.
		{"getStartOfWeek", getStartOfWeek(fixedDate), time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
		// End of week is Sunday Jan 7.
		{"getEndOfWeek", getEndOfWeek(fixedDate), time.Date(2024, 1, 7, 23, 59, 59, 999999999, time.UTC)},
		{"getStartOfMonth", getStartOfMonth(fixedDate), time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
		{"getEndOfMonth", getEndOfMonth(fixedDate), time.Date(2024, 1, 31, 23, 59, 59, 999999999, time.UTC)},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.want)
		}
	}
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
	if err := repo.CompleteReading(ctx, user.ID, done.ID); err != nil {
		t.Fatalf("CompleteReading: %v", err)
	}
	if err := repo.DeletePlan(ctx, user.ID, plan.ID); err != nil {
		t.Fatalf("DeletePlan: %v", err)
	}

	dashboard, err := repo.DashboardReadings(ctx, user.ID)
	if err != nil {
		t.Fatalf("DashboardReadings: %v", err)
	}
	if len(dashboard) != 0 {
		t.Errorf("len(DashboardReadings) = %d, want 0", len(dashboard))
	}

	active, err := repo.ActiveReadings(ctx, user.ID, 0)
	if err != nil {
		t.Fatalf("ActiveReadings: %v", err)
	}
	if len(active) != 0 {
		t.Errorf("len(ActiveReadings) = %d, want 0", len(active))
	}

	activeCount, err := repo.ActiveReadingsCount(ctx, user.ID)
	if err != nil {
		t.Fatalf("ActiveReadingsCount: %v", err)
	}
	if activeCount != 0 {
		t.Errorf("ActiveReadingsCount = %d, want 0", activeCount)
	}

	unfinished, err := repo.UnfinishedReadings(ctx, user.ID)
	if err != nil {
		t.Fatalf("UnfinishedReadings: %v", err)
	}
	if len(unfinished) != 0 {
		t.Errorf("len(UnfinishedReadings) = %d, want 0", len(unfinished))
	}

	completed, err := repo.CompletedReadings(ctx, user.ID)
	if err != nil {
		t.Fatalf("CompletedReadings: %v", err)
	}
	if len(completed) != 0 {
		t.Errorf("history leaves out deleted plans: len(CompletedReadings) = %d, want 0", len(completed))
	}

	weekly, err := repo.WeeklyCompletedCount(ctx, user.ID)
	if err != nil {
		t.Fatalf("WeeklyCompletedCount: %v", err)
	}
	if weekly != 0 {
		t.Errorf("WeeklyCompletedCount = %d, want 0", weekly)
	}

	monthly, err := repo.MonthlyCompletedCount(ctx, user.ID)
	if err != nil {
		t.Fatalf("MonthlyCompletedCount: %v", err)
	}
	if monthly != 0 {
		t.Errorf("MonthlyCompletedCount = %d, want 0", monthly)
	}

	if err := repo.CompleteReading(ctx, user.ID, pending.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("CompleteReading on a deleted plan error = %v, want ErrNotFound", err)
	}
}
