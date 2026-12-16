package handlers

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/model"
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
func (a *API) SaveSubscription(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	var req PushSubscriptionRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request")
	}

	if err := validatePushSubscription(req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	ctx := c.Request().Context()
	count, err := a.Repo.SubscriptionCount(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("counting push subscriptions: %w", err)
	}
	if count >= MaxSubscriptionsPerUser {
		return echo.NewHTTPError(http.StatusBadRequest, "maximum subscriptions reached")
	}

	subscription := model.PushSubscription{
		UserID:   user.ID,
		Endpoint: req.Endpoint,
		P256DH:   req.Keys.P256DH,
		Auth:     req.Keys.Auth,
	}

	if err := a.Repo.SaveSubscription(ctx, &subscription); err != nil {
		return fmt.Errorf("saving push subscription: %w", err)
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "subscribed"})
}

// RemoveSubscription deletes one web push subscription.
func (a *API) RemoveSubscription(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request")
	}

	if err := a.Repo.RemoveSubscription(c.Request().Context(), user.ID, req.Endpoint); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove subscription").Wrap(err)
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "unsubscribed"})
}

// RemoveAllSubscriptions deletes all of the user's web push subscriptions.
func (a *API) RemoveAllSubscriptions(c *echo.Context) error {
	user, ok := mw.GetSessionUser(c)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	if err := a.Repo.RemoveAllSubscriptions(c.Request().Context(), user.ID); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove subscriptions").Wrap(err)
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "all unsubscribed"})
}
