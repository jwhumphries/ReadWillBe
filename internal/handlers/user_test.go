package handlers

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/jwhumphries/readwillbe/internal/config"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
		require.NoError(t, err)

		user, err := repo.UserByEmail(t.Context(), "john@example.com")
		require.NoError(t, err)
		assert.Equal(t, "John Doe", user.Name)

		assert.True(t, newTestHasher().Verify("securepassword123", user.Password))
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
		require.NoError(t, err)
		assert.Equal(t, 422, rec.Code)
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
		require.NoError(t, err)
		assert.Equal(t, 422, rec.Code)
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
		require.NoError(t, err)
		assert.Equal(t, 422, rec.Code)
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
		require.NoError(t, err)
		assert.Equal(t, 422, rec.Code)
	})
}

func TestSignInWithEmailAndPassword(t *testing.T) {
	repo := setupTestRepo(t)
	cfg := config.Config{}
	createTestUser(t, repo, "login@example.com", "correctpassword123")

	t.Run("successful login", func(t *testing.T) {
		e := echo.New()
		form := url.Values{}
		form.Set("email", "login@example.com")
		form.Set("password", "correctpassword123")

		req := httptest.NewRequest("POST", "/auth/sign-in", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := (&API{Repo: repo, Config: cfg, Hasher: newTestHasher()}).SignInWithEmailAndPassword
		err := handler(c)
		require.NoError(t, err)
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
		require.NoError(t, err)
		assert.Equal(t, 422, rec.Code)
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
		require.NoError(t, err)
		assert.Equal(t, 422, rec.Code)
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
		require.NoError(t, err)
		assert.Equal(t, 422, rec.Code)
	})
}
