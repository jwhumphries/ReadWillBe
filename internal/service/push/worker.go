// Package push runs the background notification worker that delivers
// Web Push and email notifications to ReadWillBe users.
package push

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"readwillbe/internal/config"
	"readwillbe/internal/model"
	"readwillbe/internal/repository"
	"readwillbe/internal/service/email"
)

const (
	// NotificationCheckInterval is how often the worker scans for users due to
	// receive their daily notification.
	NotificationCheckInterval = 1 * time.Minute

	emailReadingsRenderLimit = 10

	// sendTimeout bounds one push delivery, matching the email sender.
	sendTimeout = 30 * time.Second
)

// RunNotificationWorker runs the notification loop until ctx is done. It
// returns at once when no notification transport is configured.
func RunNotificationWorker(ctx context.Context, logger *slog.Logger, cfg config.Config, repo *repository.Repo) {
	pushEnabled := cfg.VAPIDPublicKey != "" && cfg.VAPIDPrivateKey != ""
	emailEnabled := cfg.EmailEnabled()

	if !pushEnabled && !emailEnabled {
		logger.Info("neither vapid keys nor email configured, notification worker not started")
		return
	}

	var emailService email.Service
	if emailEnabled {
		svc, err := email.NewService(cfg)
		if err != nil {
			logger.Error("email notifications disabled", "error", err)
			emailEnabled = false
		} else {
			emailService = svc
			logger.Info("email notifications enabled", "provider", cfg.EmailProvider)
		}
	}

	if !pushEnabled && !emailEnabled {
		logger.Info("no usable notification transport, notification worker not started")
		return
	}

	if pushEnabled {
		logger.Info("push notifications enabled")
	}

	if cfg.BaseURL() == "" {
		logger.Warn("no hostname configured: links in notification email and push payloads will be relative and unusable (set READWILLBE_HOSTNAME)")
	}

	logger.Info("notification worker started")

	ticker := time.NewTicker(NotificationCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("notification worker stopped")
			return
		case now := <-ticker.C:
			processNotifications(ctx, logger, cfg, repo, emailService, pushEnabled, now)
		}
	}
}

// processNotifications sends the push and email notifications scheduled for the
// minute containing now. Push and email each have their own time, so a user is
// considered for a channel only when that channel's time matches.
func processNotifications(ctx context.Context, logger *slog.Logger, cfg config.Config, repo *repository.Repo, emailService email.Service, pushEnabled bool, now time.Time) {
	currentTime := now.In(time.Local).Format("15:04")

	var users []model.User
	err := repo.DB().WithContext(ctx).Preload("PushSubscriptions").
		Where("(notifications_enabled = ? AND notification_time = ?) OR (email_notifications_enabled = ? AND email_notification_time = ?)",
			true, currentTime, true, currentTime).
		Find(&users).Error

	if err != nil {
		logger.Error("fetching users for notifications", "error", err)
		return
	}

	logger.Debug("notification check", "clock", currentTime, "users", len(users))

	for _, user := range users {
		if ctx.Err() != nil {
			return
		}

		sendPush := pushEnabled && user.NotificationsEnabled && user.NotificationTime == currentTime
		sendEmail := emailService != nil && user.EmailNotificationsEnabled && user.EmailNotificationTime == currentTime

		if !sendPush && !sendEmail {
			logger.Debug("skipping user: no usable transport for their schedule",
				"userId", user.ID, "pushConfigured", pushEnabled, "subscriptions", len(user.PushSubscriptions), "emailConfigured", emailService != nil)
			continue
		}

		var readings []model.Reading
		db := repo.DB().WithContext(ctx)
		err := db.Preload("Plan").
			Where("plan_id IN (?)",
				db.Table("plans").Select("id").Where("user_id = ?", user.ID),
			).
			Where("status != ?", model.StatusCompleted).
			Find(&readings).Error

		if err != nil {
			logger.Error("fetching readings for notifications", "userId", user.ID, "error", err)
			continue
		}

		var activeReadings []model.Reading
		for _, r := range readings {
			if r.IsActiveToday() || r.IsOverdue() {
				activeReadings = append(activeReadings, r)
			}
		}

		if len(activeReadings) == 0 {
			logger.Debug("skipping user: no readings due today or overdue", "userId", user.ID)
			continue
		}

		if sendPush {
			if len(user.PushSubscriptions) > 0 {
				SendPushNotification(ctx, logger, cfg, repo, user)
			} else {
				logger.Debug("skipping push: no browser subscriptions", "userId", user.ID)
			}
		}

		if sendEmail {
			if err := emailService.SendDailyDigest(user, activeReadings[:min(emailReadingsRenderLimit, len(activeReadings))]); err != nil {
				logger.Error("sending daily digest email", "userId", user.ID, "error", err)
			} else {
				logger.Info("sent daily digest email", "userId", user.ID)
			}
		}
	}
}

// SendPushNotification dispatches the daily-reading push payload to every
// stored subscription for user, deleting any subscriptions the push gateway
// reports as gone.
func SendPushNotification(ctx context.Context, logger *slog.Logger, cfg config.Config, repo *repository.Repo, user model.User) {
	baseURL := cfg.BaseURL()
	payload := map[string]interface{}{
		"title": "ReadWillBe",
		"body":  "You have readings due today!",
		"icon":  baseURL + "/static/icon-192.png",
		"badge": baseURL + "/static/badge-128.png",
		"data": map[string]string{
			"url": "/",
		},
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		logger.Error("marshaling push payload", "error", err)
		return
	}

	for _, subscription := range user.PushSubscriptions {
		if ctx.Err() != nil {
			return
		}
		sendToSubscription(ctx, logger, cfg, repo, payloadBytes, subscription)
	}
}

func sendToSubscription(ctx context.Context, logger *slog.Logger, cfg config.Config, repo *repository.Repo, payload []byte, subscription model.PushSubscription) {
	sub := &webpush.Subscription{
		Endpoint: subscription.Endpoint,
		Keys: webpush.Keys{
			P256dh: subscription.P256DH,
			Auth:   subscription.Auth,
		},
	}

	resp, err := webpush.SendNotificationWithContext(ctx, payload, sub, &webpush.Options{
		HTTPClient:      &http.Client{Timeout: sendTimeout},
		Subscriber:      "mailto:noreply@readwillbe.app",
		VAPIDPublicKey:  cfg.VAPIDPublicKey,
		VAPIDPrivateKey: cfg.VAPIDPrivateKey,
		TTL:             60 * 60 * 24 * 7,
		Topic:           "daily-reading",
		Urgency:         webpush.UrgencyNormal,
	})
	if err != nil {
		logger.Error("sending push notification", "error", err)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == 410 {
		if err := repo.DB().WithContext(ctx).Delete(&subscription).Error; err != nil {
			logger.Error("deleting stale subscription", "error", err)
		} else {
			logger.Info("deleted stale subscription", "endpoint", subscription.Endpoint)
		}
	}
}
