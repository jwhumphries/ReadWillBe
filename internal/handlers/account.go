package handlers

import (
	"fmt"
	"net/http"
	"net/mail"
	"regexp"
	"strings"

	"github.com/labstack/echo/v5"

	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/repository"
	emailservice "github.com/jwhumphries/readwillbe/internal/service/email"
	"github.com/jwhumphries/readwillbe/internal/views"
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
func (a *API) AccountHandler(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return c.Redirect(http.StatusFound, "/auth/sign-in")
	}

	return render(c, 200, views.AccountPage(a.page(), &user))
}

// UpdateSettings saves the notification settings of the section the form posts.
func (a *API) UpdateSettings(c *echo.Context) error {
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
	var push *repository.PushSettings
	var email *repository.EmailSettings

	if updatePush {
		notificationTime := c.FormValue("notification_time")
		if notificationTime != "" && !timeFormatRegex.MatchString(notificationTime) {
			return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("Invalid time format: %s (expected HH:MM)", notificationTime))
		}

		push = &repository.PushSettings{
			Enabled: c.FormValue("notifications_enabled") == "on",
			Time:    notificationTime,
		}
	}

	if updateEmail {
		notificationEmail := strings.TrimSpace(c.FormValue("notification_email"))
		if notificationEmail != "" && !isValidEmail(notificationEmail) {
			return echo.NewHTTPError(http.StatusBadRequest, "Invalid email address")
		}

		emailNotificationTime := c.FormValue("email_notification_time")
		if emailNotificationTime != "" && !timeFormatRegex.MatchString(emailNotificationTime) {
			return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("Invalid time format: %s (expected HH:MM)", emailNotificationTime))
		}

		email = &repository.EmailSettings{
			Enabled: c.FormValue("email_notifications_enabled") == "on",
			Address: notificationEmail,
			Time:    emailNotificationTime,
		}
	}

	if push != nil || email != nil {
		if err := a.Repo.UpdateNotificationSettings(c.Request().Context(), user.ID, push, email); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update settings").Wrap(err)
		}
		// Evict the snapshot so the redirect renders what was just saved.
		a.UserCache.Invalidate(user.ID)
	}

	return c.Redirect(http.StatusFound, "/account")
}

// SendTestEmailHandler sends a test email to the given address or the user's own.
func (a *API) SendTestEmailHandler(c *echo.Context) error {
	if !a.Config.EmailEnabled() {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "Email not configured")
	}

	user, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	to := strings.TrimSpace(c.FormValue("email"))
	if to == "" {
		to = user.Email
	}
	if !isValidEmail(to) {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid email address")
	}

	emailService, err := emailservice.NewService(a.Config)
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
