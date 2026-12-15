package handlers

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	mw "readwillbe/internal/middleware"
	"readwillbe/internal/model"
)

// MaxSubscriptionsPerUser caps the push subscriptions one user may hold.
const MaxSubscriptionsPerUser = 10

// PushSubscriptionRequest is the browser's PushSubscription as JSON.
type PushSubscriptionRequest struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256DH string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func validatePushSubscription(req PushSubscriptionRequest) error {
	if !strings.HasPrefix(req.Endpoint, "https://") {
		return errors.New("endpoint must use HTTPS")
	}

	if req.Keys.P256DH == "" || req.Keys.Auth == "" {
		return errors.New("missing encryption keys")
	}

	if _, err := base64.RawURLEncoding.DecodeString(req.Keys.P256DH); err != nil {
		if _, err := base64.StdEncoding.DecodeString(req.Keys.P256DH); err != nil {
			return errors.New("invalid P256DH key encoding")
		}
	}

	if _, err := base64.RawURLEncoding.DecodeString(req.Keys.Auth); err != nil {
		if _, err := base64.StdEncoding.DecodeString(req.Keys.Auth); err != nil {
			return errors.New("invalid Auth key encoding")
		}
	}

	return nil
}

// SaveSubscription stores a web push subscription for the user.
func SaveSubscription(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		var req PushSubscriptionRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}

		if err := validatePushSubscription(req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}

		var count int64
		db.Model(&model.PushSubscription{}).Where("user_id = ?", user.ID).Count(&count)
		if count >= MaxSubscriptionsPerUser {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "maximum subscriptions reached"})
		}

		subscription := model.PushSubscription{
			UserID:   user.ID,
			Endpoint: req.Endpoint,
			P256DH:   req.Keys.P256DH,
			Auth:     req.Keys.Auth,
		}

		result := db.Where("user_id = ? AND endpoint = ?", user.ID, req.Endpoint).FirstOrCreate(&subscription)
		if result.Error != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to save subscription").Wrap(result.Error)
		}

		return c.JSON(http.StatusOK, map[string]string{"status": "subscribed"})
	}
}

// RemoveSubscription deletes one web push subscription.
func RemoveSubscription(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		var req struct {
			Endpoint string `json:"endpoint"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}

		result := db.Where("user_id = ? AND endpoint = ?", user.ID, req.Endpoint).Delete(&model.PushSubscription{})
		if result.Error != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove subscription").Wrap(result.Error)
		}

		return c.JSON(http.StatusOK, map[string]string{"status": "unsubscribed"})
	}
}

// RemoveAllSubscriptions deletes all of the user's web push subscriptions.
func RemoveAllSubscriptions(db *gorm.DB) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}

		result := db.Where("user_id = ?", user.ID).Delete(&model.PushSubscription{})
		if result.Error != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove subscriptions").Wrap(result.Error)
		}

		return c.JSON(http.StatusOK, map[string]string{"status": "all unsubscribed"})
	}
}
