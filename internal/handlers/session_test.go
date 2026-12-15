package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jwhumphries/readwillbe/internal/cache"
	"github.com/jwhumphries/readwillbe/internal/config"
	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"
)

type sessionApp struct {
	t    *testing.T
	e    *echo.Echo
	repo *repository.Repo
}

func newSessionApp(t *testing.T) *sessionApp {
	t.Helper()
	return newSessionAppWithConfig(t, config.Config{})
}

func newSessionAppWithConfig(t *testing.T, cfg config.Config) *sessionApp {
	t.Helper()
	repo := setupTestRepo(t)
	e := echo.New()
	e.Use(mw.UserMiddleware(repo, cache.NewUserCache(time.Minute), cfg))
	e.POST("/auth/sign-in", (&API{Repo: repo, Config: cfg, Hasher: newTestHasher()}).SignInWithEmailAndPassword)
	e.POST("/auth/sign-out", (&API{Repo: repo, Config: cfg}).SignOut)
	e.POST("/plans/draft/title", (&API{Repo: repo}).UpdateDraftTitle)
	e.POST("/api/draft", (&API{Repo: repo}).APISaveDraft)
	e.GET("/whoami", func(c *echo.Context) error {
		user, ok := mw.GetSessionUser(c)
		if !ok {
			return c.NoContent(http.StatusUnauthorized)
		}
		title, _, err := getDraftData(c, repo)
		if err != nil {
			return err
		}
		return c.String(http.StatusOK, user.Email+"|"+title)
	})
	return &sessionApp{t: t, e: e, repo: repo}
}

func (a *sessionApp) do(method, path string, form url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	a.e.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == mw.SessionCookieName {
			return c
		}
	}
	return nil
}

func (a *sessionApp) signIn(email, password string) *http.Cookie {
	rec := a.do(http.MethodPost, "/auth/sign-in", url.Values{"email": {email}, "password": {password}}, nil)
	require.Equal(a.t, http.StatusFound, rec.Code)
	cookie := sessionCookie(rec)
	require.NotNil(a.t, cookie)
	return cookie
}

func TestSessionCookieSecureFollowsConfig(t *testing.T) {
	for _, secure := range []bool{true, false} {
		t.Run(fmt.Sprintf("secure_cookies=%t", secure), func(t *testing.T) {
			app := newSessionAppWithConfig(t, config.Config{SecureCookies: secure})
			createTestUser(t, app.repo, "me@example.com", "correctpassword123")

			cookie := app.signIn("me@example.com", "correctpassword123")
			assert.Equal(t, secure, cookie.Secure, "sign-in cookie")

			cleared := sessionCookie(app.do(http.MethodPost, "/auth/sign-out", nil, cookie))
			require.NotNil(t, cleared)
			assert.Equal(t, secure, cleared.Secure, "sign-out cookie")
		})
	}
}

func TestSignInSetsDatabaseSessionCookie(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")

	cookie := app.signIn("me@example.com", "correctpassword123")
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)

	assert.NotEqual(t, cookie.Value, storedSession(t, app.repo, cookie).TokenHash, "the raw token is never stored")

	rec := app.do(http.MethodGet, "/whoami", nil, cookie)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "me@example.com|", rec.Body.String())
}

func TestUnknownSessionCookieIsAnonymousAndCleared(t *testing.T) {
	app := newSessionApp(t)

	rec := app.do(http.MethodGet, "/whoami", nil, &http.Cookie{Name: mw.SessionCookieName, Value: "forged"})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	cleared := sessionCookie(rec)
	require.NotNil(t, cleared)
	assert.Equal(t, -1, cleared.MaxAge)
}

func TestExpiredSessionIsAnonymous(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	setSessionExpiry(t, app.repo, cookie, time.Now().Add(-time.Minute))

	rec := app.do(http.MethodGet, "/whoami", nil, cookie)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	cleared := sessionCookie(rec)
	require.NotNil(t, cleared)
	assert.Equal(t, -1, cleared.MaxAge, "an expired session is cleared, not renewed")
	_, err := app.repo.SessionByToken(t.Context(), cookie.Value)
	assert.ErrorIs(t, err, repository.ErrNotFound, "expired session is not revived")
}

func storedSession(t *testing.T, repo *repository.Repo, cookie *http.Cookie) model.Session {
	t.Helper()
	sess, err := repo.SessionByToken(t.Context(), cookie.Value)
	require.NoError(t, err)
	return sess
}

func setSessionExpiry(t *testing.T, repo *repository.Repo, cookie *http.Cookie, expiresAt time.Time) {
	t.Helper()
	require.NoError(t, repo.ExtendSession(t.Context(), storedSession(t, repo, cookie).ID, expiresAt))
}

func TestSessionExpirySlidesOnUse(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	setSessionExpiry(t, app.repo, cookie, time.Now().Add(24*time.Hour))

	rec := app.do(http.MethodGet, "/whoami", nil, cookie)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.WithinDuration(t, time.Now().Add(mw.SessionDuration), storedSession(t, app.repo, cookie).ExpiresAt, time.Minute)

	renewed := sessionCookie(rec)
	require.NotNil(t, renewed, "the cookie is reissued with the new lifetime")
	assert.Equal(t, cookie.Value, renewed.Value)
	assert.Equal(t, int(mw.SessionDuration.Seconds()), renewed.MaxAge)
	assert.Equal(t, http.SameSiteLaxMode, renewed.SameSite)
}

func TestRecentlyRenewedSessionIsNotWrittenAgain(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	recent := time.Now().Add(mw.SessionDuration - mw.SessionRenewAfter/2).Truncate(time.Second)
	setSessionExpiry(t, app.repo, cookie, recent)

	rec := app.do(http.MethodGet, "/whoami", nil, cookie)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, recent.Equal(storedSession(t, app.repo, cookie).ExpiresAt), "expiry untouched within SessionRenewAfter")
	assert.Nil(t, sessionCookie(rec), "no cookie reissued within SessionRenewAfter")
}

func TestSignOutDeletesSession(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	rec := app.do(http.MethodPost, "/auth/sign-out", nil, cookie)
	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, -1, sessionCookie(rec).MaxAge)

	_, err := app.repo.SessionByToken(t.Context(), cookie.Value)
	assert.ErrorIs(t, err, repository.ErrNotFound)

	rec = app.do(http.MethodGet, "/whoami", nil, cookie)
	assert.Equal(t, http.StatusUnauthorized, rec.Code, "a copied cookie is dead after sign-out")
}

func TestSignInReplacesExistingSession(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	first := app.signIn("me@example.com", "correctpassword123")

	rec := app.do(http.MethodPost, "/auth/sign-in",
		url.Values{"email": {"me@example.com"}, "password": {"correctpassword123"}}, first)
	second := sessionCookie(rec)
	require.NotNil(t, second)
	assert.NotEqual(t, first.Value, second.Value)

	assert.Equal(t, http.StatusUnauthorized, app.do(http.MethodGet, "/whoami", nil, first).Code)
	assert.Equal(t, http.StatusOK, app.do(http.MethodGet, "/whoami", nil, second).Code)
}

func TestDraftPersistsOnSession(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	rec := app.do(http.MethodPost, "/plans/draft/title", url.Values{"title": {"Psalms"}}, cookie)
	require.Equal(t, http.StatusOK, rec.Code)

	rec = app.do(http.MethodGet, "/whoami", nil, cookie)
	assert.Equal(t, "me@example.com|Psalms", rec.Body.String())
}

func TestOversizedDraftIsRejected(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	reading := `{"date":"2026-01-01","content":"` + strings.Repeat("x", MaxContentLength) + `"}`
	n := maxDraftBytes/MaxContentLength + 1
	body := `{"title":"Big","readings":[` + strings.TrimSuffix(strings.Repeat(reading+",", n), ",") + `]}`
	req := httptest.NewRequest(http.MethodPost, "/api/draft", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	app.e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	assert.Empty(t, storedSessionDraft(t, app.repo, cookie), "nothing is stored")
}

func storedSessionDraft(t *testing.T, repo *repository.Repo, cookie *http.Cookie) string {
	t.Helper()
	draft, err := repo.SessionDraft(t.Context(), storedSession(t, repo, cookie).ID)
	require.NoError(t, err)
	return draft
}

func TestWrappedDraftTooLargeMapsTo413(t *testing.T) {
	code, _ := errorStatus(fmt.Errorf("saving draft: %w", errDraftTooLarge))
	assert.Equal(t, http.StatusRequestEntityTooLarge, code)
}

func TestSignOutClearsCookieWhenSessionDeleteFails(t *testing.T) {
	repo := setupTestRepo(t)
	require.NoError(t, repo.Close())
	e := echo.New()
	e.POST("/auth/sign-out", (&API{Repo: repo, Config: config.Config{}}).SignOut)

	req := httptest.NewRequest(http.MethodPost, "/auth/sign-out", nil)
	req.AddCookie(&http.Cookie{Name: mw.SessionCookieName, Value: "token"})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusFound, rec.Code)
	cleared := sessionCookie(rec)
	require.NotNil(t, cleared)
	assert.Equal(t, -1, cleared.MaxAge)
}
