package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/cache"
	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"

	"github.com/labstack/echo/v5"
)

// postSettings submits form values to UpdateSettings as the given user and
// returns the reloaded user record.
func postSettings(t *testing.T, repo *repository.Repo, user *model.User, form url.Values) (*httptest.ResponseRecorder, model.User) {
	t.Helper()
	return postSettingsWithCache(t, repo, cache.NewUserCache(5*time.Minute), user, form)
}

// postSettingsWithCache is postSettings with a caller-supplied user cache, for
// tests that inspect the cache afterwards.
func postSettingsWithCache(t *testing.T, repo *repository.Repo, userCache *cache.UserCache, user *model.User, form url.Values) (*httptest.ResponseRecorder, model.User) {
	t.Helper()

	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set(mw.UserKey, *user)
			return next(c)
		}
	})
	e.POST("/account/settings", (&API{Repo: repo, UserCache: userCache}).UpdateSettings)

	req := httptest.NewRequest("POST", "/account/settings", strings.NewReader(form.Encode()))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	reloaded, err := repo.UserByID(t.Context(), user.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}

	return rec, reloaded
}

// The push and email settings live in two separate forms on /account. Each
// form submits only its own fields, so the handler must leave the other
// group's fields alone rather than reading them as absent-and-therefore-off.
func TestUpdateSettings_PushFormLeavesEmailSettingsIntact(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")
	user.EmailNotificationsEnabled = true
	user.NotificationEmail = "digest@example.com"
	user.NotificationTime = "07:30"
	storeSettings(t, repo, user)

	rec, updated := postSettings(t, repo, user, url.Values{
		"section":               {"push"},
		"notifications_enabled": {"on"},
		"notification_time":     {"08:00"},
	})

	if rec.Code != http.StatusFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if !updated.NotificationsEnabled {
		t.Error("NotificationsEnabled = false, want true")
	}
	if updated.NotificationTime != "08:00" {
		t.Errorf("NotificationTime = %q, want %q", updated.NotificationTime, "08:00")
	}
	if !updated.EmailNotificationsEnabled {
		t.Error("push form must not disable email notifications")
	}
	if updated.NotificationEmail != "digest@example.com" {
		t.Errorf("push form must not clear the notification email: got %q", updated.NotificationEmail)
	}
}

func TestUpdateSettings_EmailFormLeavesPushSettingsIntact(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")
	user.NotificationsEnabled = true
	user.NotificationTime = "07:30"
	storeSettings(t, repo, user)

	rec, updated := postSettings(t, repo, user, url.Values{
		"section":                     {"email"},
		"email_notifications_enabled": {"on"},
		"notification_email":          {"digest@example.com"},
	})

	if rec.Code != http.StatusFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if !updated.EmailNotificationsEnabled {
		t.Error("EmailNotificationsEnabled = false, want true")
	}
	if updated.NotificationEmail != "digest@example.com" {
		t.Errorf("NotificationEmail = %q, want %q", updated.NotificationEmail, "digest@example.com")
	}
	if !updated.NotificationsEnabled {
		t.Error("email form must not disable push notifications")
	}
	if updated.NotificationTime != "07:30" {
		t.Errorf("email form must not clear the notification time: got %q", updated.NotificationTime)
	}
}

func TestUpdateSettings_EmailFormCanDisableEmailNotifications(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")
	user.EmailNotificationsEnabled = true
	user.NotificationEmail = "digest@example.com"
	storeSettings(t, repo, user)

	_, updated := postSettings(t, repo, user, url.Values{
		"section": {"email"},
	})

	if updated.EmailNotificationsEnabled {
		t.Error("EmailNotificationsEnabled = true, want false")
	}
	if updated.NotificationEmail != "" {
		t.Errorf("NotificationEmail = %q, want empty", updated.NotificationEmail)
	}
}

func TestUpdateSettings_PushFormCanDisablePushNotifications(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")
	user.NotificationsEnabled = true
	user.NotificationTime = "07:30"
	storeSettings(t, repo, user)

	_, updated := postSettings(t, repo, user, url.Values{
		"section":           {"push"},
		"notification_time": {"07:30"},
	})

	if updated.NotificationsEnabled {
		t.Error("NotificationsEnabled = true, want false")
	}
}

// A page cached before the section marker existed posts every field at once;
// it should keep updating every field rather than silently doing nothing.
func TestUpdateSettings_MissingSectionUpdatesEveryGroup(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")

	_, updated := postSettings(t, repo, user, url.Values{
		"notifications_enabled":       {"on"},
		"notification_time":           {"09:15"},
		"email_notifications_enabled": {"on"},
		"notification_email":          {"digest@example.com"},
	})

	if !updated.NotificationsEnabled {
		t.Error("NotificationsEnabled = false, want true")
	}
	if updated.NotificationTime != "09:15" {
		t.Errorf("NotificationTime = %q, want %q", updated.NotificationTime, "09:15")
	}
	if !updated.EmailNotificationsEnabled {
		t.Error("EmailNotificationsEnabled = false, want true")
	}
	if updated.NotificationEmail != "digest@example.com" {
		t.Errorf("NotificationEmail = %q, want %q", updated.NotificationEmail, "digest@example.com")
	}
}

func TestUpdateSettings_RejectsInvalidNotificationTime(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")

	rec, updated := postSettings(t, repo, user, url.Values{
		"section":           {"push"},
		"notification_time": {"25:00"},
	})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if updated.NotificationTime != "" {
		t.Errorf("NotificationTime = %q, want empty", updated.NotificationTime)
	}
}

func TestUpdateSettings_RejectsInvalidNotificationEmail(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")

	rec, updated := postSettings(t, repo, user, url.Values{
		"section":                     {"email"},
		"email_notifications_enabled": {"on"},
		"notification_email":          {"not-an-email"},
	})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if updated.EmailNotificationsEnabled {
		t.Error("EmailNotificationsEnabled = true, want false")
	}
	if updated.NotificationEmail != "" {
		t.Errorf("NotificationEmail = %q, want empty", updated.NotificationEmail)
	}
}

// The session user is served from a 5-minute TTL cache, so the struct reaching
// this handler can be a stale snapshot. Persisting it wholesale would revert
// any column another request changed in that window, so the handler must write
// only the fields its section owns.
func TestUpdateSettings_DoesNotRevertFieldsChangedElsewhere(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")

	// The handler is handed a stale copy, taken before another request
	// renamed the account and changed the password.
	stale := *user
	stale.Name = "Stale"
	stale.Password = "stale-hash"

	_, updated := postSettings(t, repo, &stale, url.Values{
		"section":               {"push"},
		"notifications_enabled": {"on"},
		"notification_time":     {"08:00"},
	})

	if updated.NotificationTime != "08:00" {
		t.Errorf("the submitted section should still be saved: NotificationTime = %q, want %q", updated.NotificationTime, "08:00")
	}
	if updated.Name != user.Name {
		t.Errorf("a stale session user must not revert the name: Name = %q, want %q", updated.Name, user.Name)
	}
	if updated.Password != user.Password {
		t.Error("a stale session user must not revert the password")
	}
}

// Email and push are scheduled independently, so each form owns its own time.
func TestUpdateSettings_EmailFormSavesItsOwnTime(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")
	user.NotificationTime = "07:30"
	storeSettings(t, repo, user)

	rec, updated := postSettings(t, repo, user, url.Values{
		"section":                     {"email"},
		"email_notifications_enabled": {"on"},
		"email_notification_time":     {"18:45"},
	})

	if rec.Code != http.StatusFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if updated.EmailNotificationTime != "18:45" {
		t.Errorf("EmailNotificationTime = %q, want %q", updated.EmailNotificationTime, "18:45")
	}
	if updated.NotificationTime != "07:30" {
		t.Errorf("email form must not change the push time: NotificationTime = %q, want %q", updated.NotificationTime, "07:30")
	}
}

func TestUpdateSettings_PushFormLeavesEmailTimeIntact(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")
	user.EmailNotificationTime = "18:45"
	storeSettings(t, repo, user)

	_, updated := postSettings(t, repo, user, url.Values{
		"section":           {"push"},
		"notification_time": {"07:30"},
	})

	if updated.NotificationTime != "07:30" {
		t.Errorf("NotificationTime = %q, want %q", updated.NotificationTime, "07:30")
	}
	if updated.EmailNotificationTime != "18:45" {
		t.Errorf("push form must not change the email time: EmailNotificationTime = %q, want %q", updated.EmailNotificationTime, "18:45")
	}
}

func TestUpdateSettings_RejectsInvalidEmailNotificationTime(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")

	rec, updated := postSettings(t, repo, user, url.Values{
		"section":                 {"email"},
		"email_notification_time": {"7pm"},
	})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if updated.EmailNotificationTime != "" {
		t.Errorf("EmailNotificationTime = %q, want empty", updated.EmailNotificationTime)
	}
}

// The redirect back to /account re-reads the session user. If the cached
// snapshot survived the save, the page would show the old settings for up to
// the cache TTL and look as though nothing had been saved.
func TestUpdateSettings_InvalidatesCachedUser(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")

	userCache := cache.NewUserCache(5 * time.Minute)
	userCache.Set(*user)

	rec, _ := postSettingsWithCache(t, repo, userCache, user, url.Values{
		"section":                     {"email"},
		"email_notifications_enabled": {"on"},
	})

	if rec.Code != http.StatusFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if _, found := userCache.Get(user.ID); found {
		t.Error("saving settings must evict the stale cached user")
	}
}

// storeSettings saves user's notification settings as the starting state.
func storeSettings(t *testing.T, repo *repository.Repo, user *model.User) {
	t.Helper()
	if err := repo.UpdateNotificationSettings(t.Context(), user.ID,
		&repository.PushSettings{Enabled: user.NotificationsEnabled, Time: user.NotificationTime},
		&repository.EmailSettings{Enabled: user.EmailNotificationsEnabled, Address: user.NotificationEmail, Time: user.EmailNotificationTime}); err != nil {
		t.Fatalf("UpdateNotificationSettings: %v", err)
	}
}
