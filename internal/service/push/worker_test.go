package push

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jwhumphries/readwillbe/internal/config"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"
)

type recordingEmailService struct {
	digests []string
}

func (r *recordingEmailService) SendDailyDigest(user model.User, _ []model.Reading) error {
	r.digests = append(r.digests, user.GetNotificationEmail())
	return nil
}

func (r *recordingEmailService) SendTestEmail(string) error { return nil }

func setupTestRepo(t *testing.T) *repository.Repo {
	t.Helper()
	repo, err := repository.Open(":memory:", slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.Close() })
	return repo
}

// createUserWithReadingDueToday stores user along with a plan holding one
// reading scheduled for today, so the worker has something to notify about.
func createUserWithReadingDueToday(t *testing.T, repo *repository.Repo, user *model.User) {
	t.Helper()

	require.NoError(t, repo.CreateUser(t.Context(), user))

	plan := &model.Plan{Title: "Plan", UserID: user.ID, Status: "active"}
	reading := model.Reading{
		Content:  "Genesis 1",
		Date:     time.Now(),
		DateType: model.DateTypeDay,
		Status:   model.StatusPending,
	}
	require.NoError(t, repo.CreatePlan(t.Context(), plan, []model.Reading{reading}))
}

func atClock(t *testing.T, hhmm string) time.Time {
	t.Helper()
	clock, err := time.ParseInLocation("15:04", hhmm, time.Local)
	require.NoError(t, err)
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, time.Local)
}

func TestProcessNotifications_SendsEmailAtEmailTime(t *testing.T) {
	repo := setupTestRepo(t)
	createUserWithReadingDueToday(t, repo, &model.User{
		Email:                     "reader@example.com",
		NotificationsEnabled:      true,
		NotificationTime:          "07:00",
		EmailNotificationsEnabled: true,
		EmailNotificationTime:     "18:30",
	})

	emails := &recordingEmailService{}

	processNotifications(t.Context(), slog.New(slog.DiscardHandler), config.Config{}, repo, emails, false, atClock(t, "07:00"))
	assert.Empty(t, emails.digests, "the push time must not trigger the email digest")

	processNotifications(t.Context(), slog.New(slog.DiscardHandler), config.Config{}, repo, emails, false, atClock(t, "18:30"))
	assert.Equal(t, []string{"reader@example.com"}, emails.digests)
}

// A user who only uses email never set a push time, and must still be picked up.
func TestProcessNotifications_SendsEmailWithoutPushTime(t *testing.T) {
	repo := setupTestRepo(t)
	createUserWithReadingDueToday(t, repo, &model.User{
		Email:                     "reader@example.com",
		EmailNotificationsEnabled: true,
		EmailNotificationTime:     "06:15",
	})

	emails := &recordingEmailService{}
	processNotifications(t.Context(), slog.New(slog.DiscardHandler), config.Config{}, repo, emails, false, atClock(t, "06:15"))

	assert.Equal(t, []string{"reader@example.com"}, emails.digests)
}

func TestProcessNotifications_SkipsDisabledEmail(t *testing.T) {
	repo := setupTestRepo(t)
	createUserWithReadingDueToday(t, repo, &model.User{
		Email:                 "reader@example.com",
		EmailNotificationTime: "06:15",
	})

	emails := &recordingEmailService{}
	processNotifications(t.Context(), slog.New(slog.DiscardHandler), config.Config{}, repo, emails, false, atClock(t, "06:15"))

	assert.Empty(t, emails.digests)
}

func TestRunNotificationWorker_StopsOnCancel(t *testing.T) {
	cfg := config.Config{VAPIDPublicKey: "public", VAPIDPrivateKey: "private"}
	repo := setupTestRepo(t)
	ctx, cancel := context.WithCancel(t.Context())

	done := make(chan struct{})
	go func() {
		RunNotificationWorker(ctx, slog.New(slog.DiscardHandler), cfg, repo)
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("worker returned before its context was cancelled")
	case <-time.After(20 * time.Millisecond):
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after its context was cancelled")
	}
}

func TestRunNotificationWorker_ReturnsWhenUnconfigured(t *testing.T) {
	done := make(chan struct{})
	go func() {
		RunNotificationWorker(t.Context(), slog.New(slog.DiscardHandler), config.Config{}, nil)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker without a transport should return at once")
	}
}
