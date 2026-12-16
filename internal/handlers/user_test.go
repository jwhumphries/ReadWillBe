package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/config"

	"github.com/labstack/echo/v5"
)

func TestSignUpWithEmailAndPassword(t *testing.T) {
	repo := setupTestRepo(t)
	cfg := config.Config{AllowSignup: true}

	t.Run("successful signup", func(t *testing.T) {
		e := echo.New()
		form := url.Values{}
		form.Set("name", "John Doe")
		form.Set("email", "john@example.com")
		form.Set("password", "securepassword123")

		req := httptest.NewRequest("POST", "/auth/sign-up", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := (&API{Repo: repo, Config: cfg, Hasher: newTestHasher()}).SignUpWithEmailAndPassword
		err := handler(c)
		if err != nil {
			t.Fatal(err)
		}

		user, err := repo.UserByEmail(t.Context(), "john@example.com")
		if err != nil {
			t.Fatal(err)
		}
		if user.Name != "John Doe" {
			t.Errorf("Name = %q, want %q", user.Name, "John Doe")
		}

		if !newTestHasher().Verify("securepassword123", user.Password) {
			t.Error("stored password hash does not verify the signup password")
		}
	})

	t.Run("duplicate email", func(t *testing.T) {
		createTestUser(t, repo, "duplicate@example.com", "password123")

		e := echo.New()
		form := url.Values{}
		form.Set("name", "Duplicate User")
		form.Set("email", "duplicate@example.com")
		form.Set("password", "anotherpassword123")

		req := httptest.NewRequest("POST", "/auth/sign-up", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := (&API{Repo: repo, Config: cfg, Hasher: newTestHasher()}).SignUpWithEmailAndPassword
		err := handler(c)
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(t, rec, http.StatusUnprocessableEntity)
	})

	t.Run("password too short", func(t *testing.T) {
		e := echo.New()
		form := url.Values{}
		form.Set("name", "Short Pass")
		form.Set("email", "short@example.com")
		form.Set("password", "short")

		req := httptest.NewRequest("POST", "/auth/sign-up", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := (&API{Repo: repo, Config: cfg, Hasher: newTestHasher()}).SignUpWithEmailAndPassword
		err := handler(c)
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(t, rec, http.StatusUnprocessableEntity)
	})

	t.Run("invalid email", func(t *testing.T) {
		e := echo.New()
		form := url.Values{}
		form.Set("name", "Invalid Email")
		form.Set("email", "not-an-email")
		form.Set("password", "validpassword123")

		req := httptest.NewRequest("POST", "/auth/sign-up", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := (&API{Repo: repo, Config: cfg, Hasher: newTestHasher()}).SignUpWithEmailAndPassword
		err := handler(c)
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(t, rec, http.StatusUnprocessableEntity)
	})

	t.Run("name too long", func(t *testing.T) {
		e := echo.New()
		form := url.Values{}
		form.Set("name", strings.Repeat("a", 300))
		form.Set("email", "toolong@example.com")
		form.Set("password", "validpassword123")

		req := httptest.NewRequest("POST", "/auth/sign-up", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := (&API{Repo: repo, Config: cfg, Hasher: newTestHasher()}).SignUpWithEmailAndPassword
		err := handler(c)
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(t, rec, http.StatusUnprocessableEntity)
	})
}

func TestSignInWithEmailAndPassword(t *testing.T) {
	repo := setupTestRepo(t)
	cfg := config.Config{}
	user := createTestUser(t, repo, "login@example.com", "correctpassword123")

	t.Run("successful login", func(t *testing.T) {
		e := echo.New()
		form := url.Values{}
		form.Set("email", "login@example.com")
		form.Set("password", "correctpassword123")

		req := httptest.NewRequest("POST", "/auth/sign-in", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := (&API{Repo: repo, Config: config.Config{SecureCookies: true}, Hasher: newTestHasher()}).SignInWithEmailAndPassword
		start := time.Now()
		err := handler(c)
		if err != nil {
			t.Fatal(err)
		}

		assertStatus(t, rec, http.StatusFound)
		if got := rec.Header().Get(echo.HeaderLocation); got != "/" {
			t.Errorf("Location = %q, want %q", got, "/")
		}

		cookie := sessionCookie(rec)
		if cookie == nil {
			t.Fatal("no session cookie set")
		}
		const thirtyDays = 30 * 24 * time.Hour
		if cookie.Value == "" || cookie.Path != "/" || !cookie.HttpOnly || !cookie.Secure ||
			cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge != int(thirtyDays.Seconds()) {
			t.Errorf("session cookie = %+v, want a value, Path /, HttpOnly, Secure, SameSite Lax, MaxAge %d", cookie, int(thirtyDays.Seconds()))
		}

		sess, err := repo.SessionByToken(t.Context(), cookie.Value)
		if err != nil {
			t.Fatalf("no session row for the cookie token: %v", err)
		}
		if sess.UserID != user.ID {
			t.Errorf("session UserID = %d, want %d", sess.UserID, user.ID)
		}
		if lo, hi := start.Add(thirtyDays), time.Now().Add(thirtyDays); sess.ExpiresAt.Before(lo.Add(-time.Second)) || sess.ExpiresAt.After(hi.Add(time.Second)) {
			t.Errorf("session ExpiresAt = %v, want 30 days from now (%v)", sess.ExpiresAt, lo)
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		e := echo.New()
		form := url.Values{}
		form.Set("email", "login@example.com")
		form.Set("password", "wrongpassword")

		req := httptest.NewRequest("POST", "/auth/sign-in", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := (&API{Repo: repo, Config: cfg, Hasher: newTestHasher()}).SignInWithEmailAndPassword
		err := handler(c)
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(t, rec, http.StatusUnprocessableEntity)
	})

	t.Run("non-existent user", func(t *testing.T) {
		e := echo.New()
		form := url.Values{}
		form.Set("email", "nonexistent@example.com")
		form.Set("password", "anypassword123")

		req := httptest.NewRequest("POST", "/auth/sign-in", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := (&API{Repo: repo, Config: cfg, Hasher: newTestHasher()}).SignInWithEmailAndPassword
		err := handler(c)
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(t, rec, http.StatusUnprocessableEntity)
	})

	t.Run("invalid email format", func(t *testing.T) {
		e := echo.New()
		form := url.Values{}
		form.Set("email", "not-an-email")
		form.Set("password", "anypassword123")

		req := httptest.NewRequest("POST", "/auth/sign-in", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := (&API{Repo: repo, Config: cfg, Hasher: newTestHasher()}).SignInWithEmailAndPassword
		err := handler(c)
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(t, rec, http.StatusUnprocessableEntity)
	})
}
