package middleware

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"readwillbe/internal/model"
)

// Session cookie and context keys used by the middleware package.
const (
	SessionCookieName = "readwillbe_session"
	SessionDuration   = 30 * 24 * time.Hour
	UserKey           = "session-user"
	sessionKey        = "session"
)

// SetSessionCookie writes the session token cookie.
func SetSessionCookie(c *echo.Context, token string, secure bool) {
	c.SetCookie(&http.Cookie{ //nolint:gosec // G124: Secure follows GO_ENV=production, false only for plain-HTTP local dev
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(SessionDuration.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie expires the session token cookie.
func ClearSessionCookie(c *echo.Context, secure bool) {
	c.SetCookie(&http.Cookie{ //nolint:gosec // G124: Secure follows GO_ENV=production, false only for plain-HTTP local dev
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// GetSession returns the session [UserMiddleware] loaded for this request.
func GetSession(c *echo.Context) (*model.Session, bool) {
	sess, ok := c.Get(sessionKey).(*model.Session)
	return sess, ok
}
