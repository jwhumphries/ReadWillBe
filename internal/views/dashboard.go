package views

import "github.com/jwhumphries/readwillbe/internal/model"

// ReactPlanGroup is a plan group in DashboardReadingsProps.
type ReactPlanGroup struct {
	Plan       ReactPlan      `json:"plan"`
	Readings   []ReactReading `json:"readings"`
	HasOverdue bool           `json:"hasOverdue"`
}

// ReactPlan is the plan of a ReactPlanGroup.
type ReactPlan struct {
	ID    uint   `json:"id"`
	Title string `json:"title"`
}

// ReactReading is a reading of a ReactPlanGroup.
type ReactReading struct {
	ID        uint   `json:"id"`
	Date      string `json:"date"`
	Content   string `json:"content"`
	Status    string `json:"status"`
	IsOverdue bool   `json:"isOverdue"`
}

func toReactPlanGroups(groups []model.PlanGroup) []ReactPlanGroup {
	result := make([]ReactPlanGroup, len(groups))
	for i, g := range groups {
		readings := make([]ReactReading, len(g.Readings))
		for j, r := range g.Readings {
			readings[j] = ReactReading{
				ID:        r.ID,
				Date:      r.FormattedDate(),
				Content:   r.Content,
				Status:    string(r.Status),
				IsOverdue: r.IsOverdue(),
			}
		}
		result[i] = ReactPlanGroup{
			Plan: ReactPlan{
				ID:    g.Plan.ID,
				Title: g.Plan.Title,
			},
			Readings:   readings,
			HasOverdue: g.HasOverdue(),
		}
	}
	return result
}
