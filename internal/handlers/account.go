package handlers

import (
	"fmt"
	"net/http"
	"net/mail"
	"regexp"
	"strings"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	"readwillbe/internal/cache"
	"readwillbe/internal/config"
	mw "readwillbe/internal/middleware"
	emailservice "readwillbe/internal/service/email"
	"readwillbe/internal/views"
)

var timeFormatRegex = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Settings sections. Each form on /account posts the section it owns so that
// UpdateSettings only touches that group's fields.
const (
	settingsSectionPush  = "push"
	settingsSectionEmail = "email"
)

func isValidEmail(email string) bool {
	_, err := mail.ParseAddress(email)
	return err == nil
}

// AccountHandler renders the account settings page.
func AccountHandler(cfg config.Config, _ *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		return render(c, 200, views.Account(cfg, &user))
	}
}

// UpdateSettings saves the notification settings of the section the form posts.
func UpdateSettings(db *gorm.DB, userCache *cache.UserCache) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.Redirect(http.StatusFound, "/auth/sign-in")
		}

		// The push and email settings are two separate forms on /account, and a
		// form submits nothing for an unchecked box. Without the section marker
		// the handler cannot tell "left this box off" from "this form does not
		// own that box", and saving one card would silently clear the other.
		// An absent marker updates every group, so a page cached before the
		// marker existed keeps working.
		section := c.FormValue("section")
		updatePush := section == "" || section == settingsSectionPush
		updateEmail := section == "" || section == settingsSectionEmail

		// Only the submitted section's columns are written. The session user is
		// served from a TTL cache, so persisting the whole struct would revert
		// any column another request changed while that snapshot was cached.
		updates := map[string]any{}

		if updatePush {
			notificationTime := c.FormValue("notification_time")
			if notificationTime != "" && !timeFormatRegex.MatchString(notificationTime) {
				return c.String(http.StatusBadRequest, fmt.Sprintf("Invalid time format: %s (expected HH:MM)", notificationTime))
			}

			updates["notifications_enabled"] = c.FormValue("notifications_enabled") == "on"
			updates["notification_time"] = notificationTime
		}

		if updateEmail {
			notificationEmail := strings.TrimSpace(c.FormValue("notification_email"))
			if notificationEmail != "" && !isValidEmail(notificationEmail) {
				return c.String(http.StatusBadRequest, "Invalid email address")
			}

			emailNotificationTime := c.FormValue("email_notification_time")
			if emailNotificationTime != "" && !timeFormatRegex.MatchString(emailNotificationTime) {
				return c.String(http.StatusBadRequest, fmt.Sprintf("Invalid time format: %s (expected HH:MM)", emailNotificationTime))
			}

			updates["email_notifications_enabled"] = c.FormValue("email_notifications_enabled") == "on"
			updates["notification_email"] = notificationEmail
			updates["email_notification_time"] = emailNotificationTime
		}

		if len(updates) > 0 {
			if err := db.WithContext(c.Request().Context()).Model(&user).Updates(updates).Error; err != nil {
				return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update settings").Wrap(err)
			}
			// Evict the snapshot so the redirect renders what was just saved.
			userCache.Invalidate(user.ID)
		}

		return c.Redirect(http.StatusFound, "/account")
	}
}

// SendTestEmailHandler sends a test email to the given address or the user's own.
func SendTestEmailHandler(cfg config.Config) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if !cfg.EmailEnabled() {
			return c.String(http.StatusServiceUnavailable, "Email not configured")
		}

		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		to := strings.TrimSpace(c.FormValue("email"))
		if to == "" {
			to = user.Email
		}
		if !isValidEmail(to) {
			return c.String(http.StatusBadRequest, "Invalid email address")
		}

		emailService, err := emailservice.NewService(cfg)
		if err != nil {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "Email not configured").Wrap(err)
		}

		// The provider error can name the mail host and account, so it is
		// logged rather than returned to the browser.
		if err := emailService.SendTestEmail(to); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to send test email. Check the server logs for details.").Wrap(err)
		}

		return c.String(http.StatusOK, "Test email sent successfully!")
	}
}
