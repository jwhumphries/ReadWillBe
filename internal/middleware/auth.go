// Package middleware contains Echo middleware and session helpers
// used by the readwillbe HTTP server.
package middleware

import (
	"errors"
	"fmt"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jwhumphries/readwillbe/internal/cache"
	"github.com/jwhumphries/readwillbe/internal/config"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"
)

// UserMiddleware returns Echo middleware that resolves the session cookie to a
// database session and its user (with a userCache fast path), and stores both
// on the request context. Unknown or expired tokens clear the cookie. Sessions
// slide: once [SessionRenewAfter] has passed since the last renewal, expiry
// moves to now+[SessionDuration] and the cookie is reissued to match.
func UserMiddleware(repo *repository.Repo, userCache *cache.UserCache, cfg config.Config) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			cookie, err := c.Request().Cookie(SessionCookieName)
			if err != nil || cookie.Value == "" {
				return next(c)
			}

			ctx := c.Request().Context()
			sess, err := repo.SessionByToken(ctx, cookie.Value)
			if err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					ClearSessionCookie(c, cfg.SecureCookies)
					return next(c)
				}
				return fmt.Errorf("getting session: %w", err)
			}

			user, found := userCache.Get(sess.UserID)
			if !found {
				user, err = repo.UserByID(ctx, sess.UserID)
				if err != nil {
					if errors.Is(err, repository.ErrNotFound) {
						if err := repo.DeleteSession(ctx, cookie.Value); err != nil {
							c.Logger().Warn("deleting session of missing user", "error", err)
						}
						ClearSessionCookie(c, cfg.SecureCookies)
						return next(c)
					}
					return fmt.Errorf("getting user by id: %w", err)
				}
				userCache.Set(user)
			}

			if now := time.Now(); needsRenewal(sess.ExpiresAt, now) {
				expiresAt := now.Add(SessionDuration)
				if err := repo.ExtendSession(ctx, sess.ID, expiresAt); err != nil {
					c.Logger().Warn("extending session", "sessionId", sess.ID, "error", err)
				} else {
					sess.ExpiresAt = expiresAt
					SetSessionCookie(c, cookie.Value, cfg.SecureCookies)
				}
			}

			c.Set(sessionKey, &sess)
			c.Set(UserKey, user)
			return next(c)
		}
	}
}

// GetSessionUser returns the [model.User] stored on the request context by
// [UserMiddleware], or false if no user is set.
func GetSessionUser(c *echo.Context) (model.User, bool) {
	u := c.Get(UserKey)
	if u != nil {
		user, ok := u.(model.User)
		if !ok {
			return model.User{}, false
		}
		c.Logger().Debug("found session user", "userId", user.ID)
		return user, true
	}
	return model.User{}, false
}
