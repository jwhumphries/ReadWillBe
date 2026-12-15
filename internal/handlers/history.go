package handlers

import (
	"net/http"

	"readwillbe/internal/config"
	mw "readwillbe/internal/middleware"
	"readwillbe/internal/model"
	"readwillbe/internal/views"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"
)

// HistoryHandler renders the user's completed readings, newest first.
func HistoryHandler(cfg config.Config, db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		var readings []model.Reading
		tx := db.WithContext(c.Request().Context())
		tx.Preload("Plan").
			Where("plan_id IN (?) AND status = ?",
				tx.Table("plans").Select("id").Where("user_id = ?", user.ID),
				model.StatusCompleted,
			).
			Order("completed_at DESC").
			Find(&readings)

		return render(c, 200, views.History(cfg, &user, readings))
	}
}
