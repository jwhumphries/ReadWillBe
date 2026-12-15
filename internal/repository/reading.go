package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"readwillbe/internal/model"
)

func getStartOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func getEndOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 23, 59, 59, 999999999, t.Location())
}

func getStartOfWeek(t time.Time) time.Time {
	weekday := int(t.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	offset := weekday - 1
	return getStartOfDay(t.AddDate(0, 0, -offset))
}

func getEndOfWeek(t time.Time) time.Time {
	weekday := int(t.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	offset := 7 - weekday
	return getEndOfDay(t.AddDate(0, 0, offset))
}

func getStartOfMonth(t time.Time) time.Time {
	y, m, _ := t.Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, t.Location())
}

func getEndOfMonth(t time.Time) time.Time {
	y, m, _ := t.Date()
	return getEndOfDay(time.Date(y, m+1, 0, 0, 0, 0, 0, t.Location()))
}

// userPlanIDs selects the IDs of userID's plans that are not deleted.
func (r *Repo) userPlanIDs(tx *gorm.DB, userID uint) *gorm.DB {
	return tx.Model(&model.Plan{}).Select("id").Where("user_id = ?", userID)
}

// allUserPlanIDs selects the IDs of all of userID's plans, deleted or not.
func (r *Repo) allUserPlanIDs(tx *gorm.DB, userID uint) *gorm.DB {
	return tx.Table("plans").Select("id").Where("user_id = ?", userID)
}

// DashboardReadings returns userID's unfinished readings that are due by the
// end of their period, with their plans. Future readings are left out.
func (r *Repo) DashboardReadings(ctx context.Context, userID uint) ([]model.Reading, error) {
	now := time.Now() // Uses time.Local if set
	endDay := getEndOfDay(now)
	endWeek := getEndOfWeek(now)
	endMonth := getEndOfMonth(now)

	tx := r.db.WithContext(ctx)
	var readings []model.Reading
	err := tx.Preload("Plan").
		Where("plan_id IN (?)", r.userPlanIDs(tx, userID)).
		Where("status != ?", model.StatusCompleted).
		Where(
			tx.Where("date_type = ? AND date <= ?", model.DateTypeDay, endDay).
				Or("date_type = ? AND date <= ?", model.DateTypeWeek, endWeek).
				Or("date_type = ? AND date <= ?", model.DateTypeMonth, endMonth),
		).
		Find(&readings).Error
	if err != nil {
		return nil, fmt.Errorf("list dashboard readings: %w", err)
	}
	return readings, nil
}

// activeToday narrows the readings query q to userID's unfinished readings
// whose period contains today. tx is the session that builds the conditions.
func activeToday(tx, q *gorm.DB, userID uint) *gorm.DB {
	now := time.Now()
	startDay, endDay := getStartOfDay(now), getEndOfDay(now)
	startWeek, endWeek := getStartOfWeek(now), getEndOfWeek(now)
	startMonth, endMonth := getStartOfMonth(now), getEndOfMonth(now)

	return q.Joins("JOIN plans ON plans.id = readings.plan_id").
		Where("plans.user_id = ? AND readings.status != ?", userID, model.StatusCompleted).
		Where(
			tx.Where("readings.date_type = ? AND readings.date >= ? AND readings.date <= ?", model.DateTypeDay, startDay, endDay).
				Or("readings.date_type = ? AND readings.date >= ? AND readings.date <= ?", model.DateTypeWeek, startWeek, endWeek).
				Or("readings.date_type = ? AND readings.date >= ? AND readings.date <= ?", model.DateTypeMonth, startMonth, endMonth),
		)
}

// ActiveReadingsCount counts userID's unfinished readings active today.
func (r *Repo) ActiveReadingsCount(ctx context.Context, userID uint) (int64, error) {
	tx := r.db.WithContext(ctx)
	var count int64
	if err := activeToday(tx, tx.Model(&model.Reading{}), userID).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("count active readings: %w", err)
	}
	return count, nil
}

// ActiveReadings returns up to limit of userID's unfinished readings active
// today, with their plans. A limit of 0 returns them all.
func (r *Repo) ActiveReadings(ctx context.Context, userID uint, limit int) ([]model.Reading, error) {
	tx := r.db.WithContext(ctx)
	q := activeToday(tx, tx.Preload("Plan"), userID)
	if limit > 0 {
		q = q.Limit(limit)
	}
	var readings []model.Reading
	if err := q.Find(&readings).Error; err != nil {
		return nil, fmt.Errorf("list active readings: %w", err)
	}
	return readings, nil
}

// UnfinishedReadings returns all of userID's readings that are not
// completed, with their plans.
func (r *Repo) UnfinishedReadings(ctx context.Context, userID uint) ([]model.Reading, error) {
	tx := r.db.WithContext(ctx)
	var readings []model.Reading
	err := tx.Preload("Plan").
		Where("plan_id IN (?)", r.allUserPlanIDs(tx, userID)).
		Where("status != ?", model.StatusCompleted).
		Find(&readings).Error
	if err != nil {
		return nil, fmt.Errorf("list unfinished readings: %w", err)
	}
	return readings, nil
}

// CompletedReadings returns userID's completed readings, newest first, with
// their plans.
func (r *Repo) CompletedReadings(ctx context.Context, userID uint) ([]model.Reading, error) {
	tx := r.db.WithContext(ctx)
	var readings []model.Reading
	err := tx.Preload("Plan").
		Where("plan_id IN (?) AND status = ?", r.allUserPlanIDs(tx, userID), model.StatusCompleted).
		Order("completed_at DESC").
		Find(&readings).Error
	if err != nil {
		return nil, fmt.Errorf("list completed readings: %w", err)
	}
	return readings, nil
}

// completedBetween counts userID's readings completed in [start, end].
func (r *Repo) completedBetween(ctx context.Context, userID uint, start, end time.Time) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Reading{}).
		Joins("JOIN plans ON plans.id = readings.plan_id").
		Where("plans.user_id = ? AND readings.status = ?", userID, model.StatusCompleted).
		Where("readings.completed_at >= ? AND readings.completed_at <= ?", start, end).
		Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("count completed readings: %w", err)
	}
	return count, nil
}

// WeeklyCompletedCount counts userID's readings completed this week.
func (r *Repo) WeeklyCompletedCount(ctx context.Context, userID uint) (int64, error) {
	now := time.Now()
	return r.completedBetween(ctx, userID, getStartOfWeek(now), getEndOfWeek(now))
}

// MonthlyCompletedCount counts userID's readings completed this month.
func (r *Repo) MonthlyCompletedCount(ctx context.Context, userID uint) (int64, error) {
	now := time.Now()
	return r.completedBetween(ctx, userID, getStartOfMonth(now), getEndOfMonth(now))
}

// updateUserReading applies updates to a reading in one of userID's plans,
// or returns ErrNotFound.
func (r *Repo) updateUserReading(ctx context.Context, userID, readingID uint, updates map[string]any) error {
	tx := r.db.WithContext(ctx)
	res := tx.Model(&model.Reading{}).
		Where("id = ? AND plan_id IN (?)", readingID, r.allUserPlanIDs(tx, userID)).
		Updates(updates)
	if res.Error != nil {
		return fmt.Errorf("update reading: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// CompleteReading marks a reading in one of userID's plans completed now.
func (r *Repo) CompleteReading(ctx context.Context, userID, readingID uint) error {
	return r.updateUserReading(ctx, userID, readingID, map[string]any{
		"status":       model.StatusCompleted,
		"completed_at": time.Now(),
	})
}

// UncompleteReading marks a reading in one of userID's plans pending again.
func (r *Repo) UncompleteReading(ctx context.Context, userID, readingID uint) error {
	return r.updateUserReading(ctx, userID, readingID, map[string]any{
		"status":       model.StatusPending,
		"completed_at": nil,
	})
}

// UpdateReadingContent changes the content of a reading in one of userID's plans.
func (r *Repo) UpdateReadingContent(ctx context.Context, userID, readingID uint, content string) error {
	return r.updateUserReading(ctx, userID, readingID, map[string]any{"content": content})
}
