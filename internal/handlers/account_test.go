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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	require.NoError(t, err)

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

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.True(t, updated.NotificationsEnabled)
	assert.Equal(t, "08:00", updated.NotificationTime)
	assert.True(t, updated.EmailNotificationsEnabled, "push form must not disable email notifications")
	assert.Equal(t, "digest@example.com", updated.NotificationEmail, "push form must not clear the notification email")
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

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.True(t, updated.EmailNotificationsEnabled)
	assert.Equal(t, "digest@example.com", updated.NotificationEmail)
	assert.True(t, updated.NotificationsEnabled, "email form must not disable push notifications")
	assert.Equal(t, "07:30", updated.NotificationTime, "email form must not clear the notification time")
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

	assert.False(t, updated.EmailNotificationsEnabled)
	assert.Empty(t, updated.NotificationEmail)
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

	assert.False(t, updated.NotificationsEnabled)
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

	assert.True(t, updated.NotificationsEnabled)
	assert.Equal(t, "09:15", updated.NotificationTime)
	assert.True(t, updated.EmailNotificationsEnabled)
	assert.Equal(t, "digest@example.com", updated.NotificationEmail)
}

func TestUpdateSettings_RejectsInvalidNotificationTime(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")

	rec, updated := postSettings(t, repo, user, url.Values{
		"section":           {"push"},
		"notification_time": {"25:00"},
	})

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, updated.NotificationTime)
}

func TestUpdateSettings_RejectsInvalidNotificationEmail(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")

	rec, updated := postSettings(t, repo, user, url.Values{
		"section":                     {"email"},
		"email_notifications_enabled": {"on"},
		"notification_email":          {"not-an-email"},
	})

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.False(t, updated.EmailNotificationsEnabled)
	assert.Empty(t, updated.NotificationEmail)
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

	assert.Equal(t, "08:00", updated.NotificationTime, "the submitted section should still be saved")
	assert.Equal(t, user.Name, updated.Name, "a stale session user must not revert the name")
	assert.Equal(t, user.Password, updated.Password, "a stale session user must not revert the password")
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

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "18:45", updated.EmailNotificationTime)
	assert.Equal(t, "07:30", updated.NotificationTime, "email form must not change the push time")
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

	assert.Equal(t, "07:30", updated.NotificationTime)
	assert.Equal(t, "18:45", updated.EmailNotificationTime, "push form must not change the email time")
}

func TestUpdateSettings_RejectsInvalidEmailNotificationTime(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "reader@example.com", "password123")

	rec, updated := postSettings(t, repo, user, url.Values{
		"section":                 {"email"},
		"email_notification_time": {"7pm"},
	})

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, updated.EmailNotificationTime)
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

	assert.Equal(t, http.StatusFound, rec.Code)
	_, found := userCache.Get(user.ID)
	assert.False(t, found, "saving settings must evict the stale cached user")
}

// storeSettings saves user's notification settings as the starting state.
func storeSettings(t *testing.T, repo *repository.Repo, user *model.User) {
	t.Helper()
	require.NoError(t, repo.UpdateNotificationSettings(t.Context(), user.ID,
		&repository.PushSettings{Enabled: user.NotificationsEnabled, Time: user.NotificationTime},
		&repository.EmailSettings{Enabled: user.EmailNotificationsEnabled, Address: user.NotificationEmail, Time: user.EmailNotificationTime}))
}
