package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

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
	a.t.Helper()
	if rec.Code != http.StatusFound {
		a.t.Fatalf("sign-in status = %d, want %d (body %q)", rec.Code, http.StatusFound, rec.Body.String())
	}
	cookie := sessionCookie(rec)
	if cookie == nil {
		a.t.Fatal("sign-in set no session cookie")
	}
	return cookie
}

func TestSessionCookieSecureFollowsConfig(t *testing.T) {
	for _, secure := range []bool{true, false} {
		t.Run(fmt.Sprintf("secure_cookies=%t", secure), func(t *testing.T) {
			app := newSessionAppWithConfig(t, config.Config{SecureCookies: secure})
			createTestUser(t, app.repo, "me@example.com", "correctpassword123")

			cookie := app.signIn("me@example.com", "correctpassword123")
			if cookie.Secure != secure {
				t.Errorf("sign-in cookie Secure = %t, want %t", cookie.Secure, secure)
			}

			cleared := sessionCookie(app.do(http.MethodPost, "/auth/sign-out", nil, cookie))
			if cleared == nil {
				t.Fatal("sign-out set no session cookie")
			}
			if cleared.Secure != secure {
				t.Errorf("sign-out cookie Secure = %t, want %t", cleared.Secure, secure)
			}
		})
	}
}

func TestSignInSetsDatabaseSessionCookie(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")

	cookie := app.signIn("me@example.com", "correctpassword123")
	if !cookie.HttpOnly {
		t.Error("session cookie is not HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("SameSite = %v, want %v", cookie.SameSite, http.SameSiteLaxMode)
	}

	if storedSession(t, app.repo, cookie).TokenHash == cookie.Value {
		t.Error("the raw token is never stored")
	}

	rec := app.do(http.MethodGet, "/whoami", nil, cookie)
	assertStatus(t, rec, http.StatusOK)
	if got := rec.Body.String(); got != "me@example.com|" {
		t.Errorf("body = %q, want %q", got, "me@example.com|")
	}
}

func TestUnknownSessionCookieIsAnonymousAndCleared(t *testing.T) {
	app := newSessionApp(t)

	rec := app.do(http.MethodGet, "/whoami", nil, &http.Cookie{Name: mw.SessionCookieName, Value: "forged"})
	assertStatus(t, rec, http.StatusUnauthorized)
	cleared := sessionCookie(rec)
	if cleared == nil {
		t.Fatal("no session cookie set")
	}
	if cleared.MaxAge != -1 {
		t.Errorf("MaxAge = %d, want -1", cleared.MaxAge)
	}
}

func TestExpiredSessionIsAnonymous(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	setSessionExpiry(t, app.repo, cookie, time.Now().Add(-time.Minute))

	rec := app.do(http.MethodGet, "/whoami", nil, cookie)
	assertStatus(t, rec, http.StatusUnauthorized)
	cleared := sessionCookie(rec)
	if cleared == nil {
		t.Fatal("no session cookie set")
	}
	if cleared.MaxAge != -1 {
		t.Errorf("an expired session is cleared, not renewed: MaxAge = %d, want -1", cleared.MaxAge)
	}
	if _, err := app.repo.SessionByToken(t.Context(), cookie.Value); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("expired session is not revived: error = %v, want ErrNotFound", err)
	}
}

func storedSession(t *testing.T, repo *repository.Repo, cookie *http.Cookie) model.Session {
	t.Helper()
	sess, err := repo.SessionByToken(t.Context(), cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func setSessionExpiry(t *testing.T, repo *repository.Repo, cookie *http.Cookie, expiresAt time.Time) {
	t.Helper()
	if err := repo.ExtendSession(t.Context(), storedSession(t, repo, cookie).ID, expiresAt); err != nil {
		t.Fatal(err)
	}
}

func TestSessionExpirySlidesOnUse(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	setSessionExpiry(t, app.repo, cookie, time.Now().Add(24*time.Hour))

	rec := app.do(http.MethodGet, "/whoami", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
	}
	want := time.Now().Add(mw.SessionDuration)
	if got := storedSession(t, app.repo, cookie).ExpiresAt; got.Sub(want).Abs() > time.Minute {
		t.Errorf("ExpiresAt = %v, want within 1m of %v", got, want)
	}

	renewed := sessionCookie(rec)
	if renewed == nil {
		t.Fatal("the cookie is reissued with the new lifetime: no session cookie set")
	}
	if renewed.Value != cookie.Value {
		t.Errorf("renewed Value = %q, want %q", renewed.Value, cookie.Value)
	}
	if want := int(mw.SessionDuration.Seconds()); renewed.MaxAge != want {
		t.Errorf("MaxAge = %d, want %d", renewed.MaxAge, want)
	}
	if renewed.SameSite != http.SameSiteLaxMode {
		t.Errorf("SameSite = %v, want %v", renewed.SameSite, http.SameSiteLaxMode)
	}
}

func TestRecentlyRenewedSessionIsNotWrittenAgain(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	recent := time.Now().Add(mw.SessionDuration - mw.SessionRenewAfter/2).Truncate(time.Second)
	setSessionExpiry(t, app.repo, cookie, recent)

	rec := app.do(http.MethodGet, "/whoami", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := storedSession(t, app.repo, cookie).ExpiresAt; !recent.Equal(got) {
		t.Errorf("expiry untouched within SessionRenewAfter: ExpiresAt = %v, want %v", got, recent)
	}
	if c := sessionCookie(rec); c != nil {
		t.Errorf("no cookie reissued within SessionRenewAfter, got %v", c)
	}
}

func TestSignOutDeletesSession(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	rec := app.do(http.MethodPost, "/auth/sign-out", nil, cookie)
	assertStatus(t, rec, http.StatusFound)
	cleared := sessionCookie(rec)
	if cleared == nil {
		t.Fatal("sign-out set no session cookie")
	}
	if cleared.MaxAge != -1 {
		t.Errorf("MaxAge = %d, want -1", cleared.MaxAge)
	}

	if _, err := app.repo.SessionByToken(t.Context(), cookie.Value); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("SessionByToken after sign-out error = %v, want ErrNotFound", err)
	}

	rec = app.do(http.MethodGet, "/whoami", nil, cookie)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("a copied cookie is dead after sign-out: status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestSignInReplacesExistingSession(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	first := app.signIn("me@example.com", "correctpassword123")

	rec := app.do(http.MethodPost, "/auth/sign-in",
		url.Values{"email": {"me@example.com"}, "password": {"correctpassword123"}}, first)
	second := sessionCookie(rec)
	if second == nil {
		t.Fatal("second sign-in set no session cookie")
	}
	if second.Value == first.Value {
		t.Error("second sign-in reused the first session token")
	}

	assertStatus(t, app.do(http.MethodGet, "/whoami", nil, first), http.StatusUnauthorized)
	assertStatus(t, app.do(http.MethodGet, "/whoami", nil, second), http.StatusOK)
}

func TestDraftPersistsOnSession(t *testing.T) {
	app := newSessionApp(t)
	createTestUser(t, app.repo, "me@example.com", "correctpassword123")
	cookie := app.signIn("me@example.com", "correctpassword123")

	req := httptest.NewRequest(http.MethodPost, "/api/draft", strings.NewReader(`{"title":"Psalms","readings":[]}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	app.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
	}

	rec = app.do(http.MethodGet, "/whoami", nil, cookie)
	if got := rec.Body.String(); got != "me@example.com|Psalms" {
		t.Errorf("body = %q, want %q", got, "me@example.com|Psalms")
	}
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

	assertStatus(t, rec, http.StatusRequestEntityTooLarge)
	if draft := storedSessionDraft(t, app.repo, cookie); draft != "" {
		t.Errorf("nothing is stored, got draft %q", draft)
	}
}

func storedSessionDraft(t *testing.T, repo *repository.Repo, cookie *http.Cookie) string {
	t.Helper()
	draft, err := repo.SessionDraft(t.Context(), storedSession(t, repo, cookie).ID)
	if err != nil {
		t.Fatal(err)
	}
	return draft
}

func TestWrappedDraftTooLargeMapsTo413(t *testing.T) {
	code, _ := errorStatus(fmt.Errorf("saving draft: %w", errDraftTooLarge))
	if code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", code, http.StatusRequestEntityTooLarge)
	}
}

func TestSignOutClearsCookieWhenSessionDeleteFails(t *testing.T) {
	repo := setupTestRepo(t)
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.POST("/auth/sign-out", (&API{Repo: repo, Config: config.Config{}}).SignOut)

	req := httptest.NewRequest(http.MethodPost, "/auth/sign-out", nil)
	req.AddCookie(&http.Cookie{Name: mw.SessionCookieName, Value: "token"})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assertStatus(t, rec, http.StatusFound)
	cleared := sessionCookie(rec)
	if cleared == nil {
		t.Fatal("sign-out set no session cookie")
	}
	if cleared.MaxAge != -1 {
		t.Errorf("MaxAge = %d, want -1", cleared.MaxAge)
	}
}
