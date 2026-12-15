package views

import (
	"fmt"
	"strconv"
	"time"

	"github.com/a-h/templ"

	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/views/components"
)

// planEditorReadings maps a saved plan's readings to PlanEditor rows.
func planEditorReadings(readings []model.Reading) []PlanEditorReading {
	result := make([]PlanEditorReading, len(readings))
	for i, r := range readings {
		result[i] = PlanEditorReading{
			ID:       strconv.FormatUint(uint64(r.ID), 10),
			Date:     formatDateForReact(r.Date, r.DateType),
			DateType: string(r.DateType),
			Content:  r.Content,
		}
	}
	return result
}

// draftEditorReadings maps the manual plan draft to PlanEditor rows.
func draftEditorReadings(readings []ManualReading) []PlanEditorReading {
	result := make([]PlanEditorReading, len(readings))
	for i, r := range readings {
		result[i] = PlanEditorReading{ID: r.ID, Date: r.Date, Content: r.Content}
	}
	return result
}

// formatDateForReact formats a date the way PlanEditor parses its date type.
func formatDateForReact(date time.Time, dateType model.DateType) string {
	switch dateType {
	case model.DateTypeWeek:
		year, week := date.ISOWeek()
		return fmt.Sprintf("%d-W%02d", year, week)
	case model.DateTypeMonth:
		return date.Format("January 2006")
	case model.DateTypeDay:
		fallthrough
	default:
		return date.Format("2006-01-02")
	}
}

// calculateProgress is the percentage of readings completed.
func calculateProgress(readings []model.Reading) int {
	if len(readings) == 0 {
		return 0
	}
	completed := 0
	for _, r := range readings {
		if r.Status == model.StatusCompleted {
			completed++
		}
	}
	return int((float64(completed) / float64(len(readings))) * 100)
}

// deletePlanModal confirms deleting plan, then swaps the reloaded page in.
func deletePlanModal(plan model.Plan) components.ConfirmModalProps {
	return components.ConfirmModalProps{
		ID:           fmt.Sprintf("delete_plan_modal_%d", plan.ID),
		TriggerLabel: "Delete",
		TriggerClass: "btn-error",
		TriggerIcon:  TrashIcon("h-4 w-4"),
		Title:        "Delete Plan",
		Message:      "Are you sure you want to delete this plan? This will delete all associated readings and cannot be undone.",
		ConfirmLabel: "Delete",
		ConfirmAttrs: templ.Attributes{"hx-delete": fmt.Sprintf("/plans/%d", plan.ID), "hx-target": "body"},
	}
}
