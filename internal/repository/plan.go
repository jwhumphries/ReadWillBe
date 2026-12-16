package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/jwhumphries/readwillbe/internal/model"
)

// Plan statuses set by the CSV import.
const (
	planActive = "active"
	planFailed = "failed"
)

// PlansForUser returns userID's plans with their readings, by title.
func (r *Repo) PlansForUser(ctx context.Context, userID uint) ([]model.Plan, error) {
	var plans []model.Plan
	err := r.db.WithContext(ctx).Preload("Readings").Where("user_id = ?", userID).Order("title ASC").Find(&plans).Error
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	return plans, nil
}

// PlanForUser returns one of userID's plans without its readings, or ErrNotFound.
func (r *Repo) PlanForUser(ctx context.Context, userID, planID uint) (model.Plan, error) {
	var plan model.Plan
	if err := r.db.WithContext(ctx).First(&plan, "id = ? AND user_id = ?", planID, userID).Error; err != nil {
		return model.Plan{}, fmt.Errorf("find plan: %w", mapErr(err))
	}
	return plan, nil
}

// PlanWithReadings returns one of userID's plans with its readings, or ErrNotFound.
func (r *Repo) PlanWithReadings(ctx context.Context, userID, planID uint) (model.Plan, error) {
	var plan model.Plan
	if err := r.db.WithContext(ctx).Preload("Readings").First(&plan, "id = ? AND user_id = ?", planID, userID).Error; err != nil {
		return model.Plan{}, fmt.Errorf("find plan: %w", mapErr(err))
	}
	return plan, nil
}

// CreatePlan stores plan and readings in one transaction, setting their IDs.
func (r *Repo) CreatePlan(ctx context.Context, plan *model.Plan, readings []model.Reading) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(plan).Error; err != nil {
			return err
		}
		if len(readings) == 0 {
			return nil
		}
		for i := range readings {
			readings[i].PlanID = plan.ID
		}
		return tx.Create(&readings).Error
	})
	if err != nil {
		return fmt.Errorf("create plan: %w", err)
	}
	return nil
}

// FinishPlanImport stores the readings parsed for a processing plan and
// marks the plan active, in one transaction.
func (r *Repo) FinishPlanImport(ctx context.Context, planID uint, readings []model.Reading) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for i := range readings {
			readings[i].PlanID = planID
		}
		if err := tx.Create(&readings).Error; err != nil {
			return err
		}
		return tx.Model(&model.Plan{}).Where("id = ?", planID).Update("status", planActive).Error
	})
	if err != nil {
		return fmt.Errorf("finish plan import: %w", err)
	}
	return nil
}

// FailPlanImport marks a processing plan failed with message.
func (r *Repo) FailPlanImport(ctx context.Context, planID uint, message string) error {
	err := r.db.WithContext(ctx).Model(&model.Plan{}).Where("id = ?", planID).
		Updates(map[string]any{"status": planFailed, "error_message": message}).Error
	if err != nil {
		return fmt.Errorf("fail plan import: %w", err)
	}
	return nil
}

// RenamePlan sets the title of one of userID's plans, or returns ErrNotFound.
func (r *Repo) RenamePlan(ctx context.Context, userID, planID uint, title string) error {
	res := r.db.WithContext(ctx).Model(&model.Plan{}).Where("id = ? AND user_id = ?", planID, userID).Update("title", title)
	if res.Error != nil {
		return fmt.Errorf("rename plan: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// DeletePlan deletes one of userID's plans, or returns ErrNotFound.
func (r *Repo) DeletePlan(ctx context.Context, userID, planID uint) error {
	res := r.db.WithContext(ctx).Where("id = ? AND user_id = ?", planID, userID).Delete(&model.Plan{})
	if res.Error != nil {
		return fmt.Errorf("delete plan: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// PlanEdit is a new title and set of readings for a plan.
type PlanEdit struct {
	Title string
	// Update holds existing readings of the plan with their new Date,
	// DateType and Content.
	Update []model.Reading
	// Create holds readings to add to the plan.
	Create []model.Reading
	// Delete holds the IDs of readings to remove from the plan.
	Delete []uint
}

// EditPlan applies edit to the plan in one transaction. The caller checks
// that the plan belongs to the user.
func (r *Repo) EditPlan(ctx context.Context, planID uint, edit PlanEdit) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Plan{}).Where("id = ?", planID).Update("title", edit.Title).Error; err != nil {
			return err
		}
		for _, reading := range edit.Update {
			err := tx.Model(&model.Reading{}).Where("id = ? AND plan_id = ?", reading.ID, planID).
				Updates(map[string]any{"date": reading.Date, "date_type": reading.DateType, "content": reading.Content}).Error
			if err != nil {
				return err
			}
		}
		if len(edit.Create) > 0 {
			for i := range edit.Create {
				edit.Create[i].PlanID = planID
			}
			if err := tx.Create(&edit.Create).Error; err != nil {
				return err
			}
		}
		if len(edit.Delete) > 0 {
			if err := tx.Where("id IN ? AND plan_id = ?", edit.Delete, planID).Delete(&model.Reading{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("edit plan: %w", err)
	}
	return nil
}

// DeleteReading deletes a reading of planID, or returns ErrNotFound. The
// caller checks that the plan belongs to the user.
func (r *Repo) DeleteReading(ctx context.Context, planID, readingID uint) error {
	res := r.db.WithContext(ctx).Where("id = ? AND plan_id = ?", readingID, planID).Delete(&model.Reading{})
	if res.Error != nil {
		return fmt.Errorf("delete reading: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
