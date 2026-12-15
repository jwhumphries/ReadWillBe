package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"time"

	"github.com/labstack/echo/v5"

	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"
	"github.com/jwhumphries/readwillbe/internal/views"
)

// Field limits for sign-up.
const (
	MaxNameLength     = 255
	MaxEmailLength    = 254
	MinPasswordLength = 12
	MaxPasswordLength = 128
)

// SignUp renders the sign-up page.
func (a *API) SignUp(c *echo.Context) error {
	csrf, _ := c.Get("csrf").(string)
	return render(c, 200, views.SignUpPage(a.Config, csrf, nil))
}

// SignUpWithEmailAndPassword creates a user and signs them in.
func (a *API) SignUpWithEmailAndPassword(c *echo.Context) error {
	name := c.FormValue("name")
	email := c.FormValue("email")
	password := c.FormValue("password")
	csrf, _ := c.Get("csrf").(string)

	if len(name) == 0 || len(name) > MaxNameLength {
		return render(c, 422, views.SignUpPage(a.Config, csrf, fmt.Errorf("name must be between 1 and %d characters", MaxNameLength)))
	}

	if len(email) > MaxEmailLength {
		return render(c, 422, views.SignUpPage(a.Config, csrf, fmt.Errorf("email must be less than %d characters", MaxEmailLength)))
	}

	parsedEmail, err := mail.ParseAddress(email)
	if err != nil {
		return render(c, 422, views.SignUpPage(a.Config, csrf, errors.New("invalid email address")))
	}
	email = parsedEmail.Address

	if len(password) < MinPasswordLength || len(password) > MaxPasswordLength {
		return render(c, 422, views.SignUpPage(a.Config, csrf, fmt.Errorf("password must be between %d and %d characters", MinPasswordLength, MaxPasswordLength)))
	}

	ctx := c.Request().Context()
	taken, err := a.Repo.EmailTaken(ctx, email)
	if err != nil {
		return fmt.Errorf("checking email: %w", err)
	}
	if taken {
		return render(c, 422, views.SignUpPage(a.Config, csrf, errors.New("email already registered")))
	}

	hash, err := a.Hasher.Hash(password)
	if err != nil {
		return render(c, 422, views.SignUpPage(a.Config, csrf, errors.New("internal server error")))
	}

	user := model.User{
		Name:      name,
		Email:     email,
		Password:  hash,
		CreatedAt: time.Now(),
	}

	if dbErr := a.Repo.CreateUser(ctx, &user); dbErr != nil {
		if errors.Is(dbErr, repository.ErrConflict) {
			return render(c, 422, views.SignUpPage(a.Config, csrf, errors.New("email already registered")))
		}
		wrappedErr := fmt.Errorf("creating user: %w", dbErr)
		return render(c, 422, views.SignUpPage(a.Config, csrf, wrappedErr))
	}

	token, err := a.Repo.CreateSession(ctx, user.ID, mw.SessionDuration)
	if err != nil {
		return render(c, 422, views.SignUpPage(a.Config, csrf, fmt.Errorf("internal server error: %w", err)))
	}
	mw.SetSessionCookie(c, token, a.Config.SecureCookies)

	return c.Redirect(http.StatusFound, "/")
}

// SignIn renders the sign-in page.
func (a *API) SignIn(c *echo.Context) error {
	csrf, _ := c.Get("csrf").(string)
	return render(c, 200, views.SignInPage(a.Config, csrf, nil))
}

// SignInWithEmailAndPassword checks the credentials and starts a session.
func (a *API) SignInWithEmailAndPassword(c *echo.Context) error {
	email := c.FormValue("email")
	password := c.FormValue("password")

	csrf, _ := c.Get("csrf").(string)

	_, err := mail.ParseAddress(email)
	if err != nil {
		a.Hasher.BurnVerify(password)
		return render(c, 422, views.SignInPage(a.Config, csrf, errors.New("invalid email or password")))
	}

	user, dbErr := a.Repo.UserByEmail(c.Request().Context(), email)
	if dbErr != nil {
		a.Hasher.BurnVerify(password)
		return render(c, 422, views.SignInPage(a.Config, csrf, errors.New("invalid email or password")))
	}

	if user.Password == "" {
		a.Hasher.BurnVerify(password)
		return render(c, 422, views.SignInPage(a.Config, csrf, errors.New("invalid email or password")))
	}

	if !a.Hasher.Verify(password, user.Password) {
		return render(c, 422, views.SignInPage(a.Config, csrf, errors.New("invalid email or password")))
	}

	ctx := c.Request().Context()
	// A fresh token on every sign-in; drop any session this browser held.
	if old, cookieErr := c.Request().Cookie(mw.SessionCookieName); cookieErr == nil {
		if err := a.Repo.DeleteSession(ctx, old.Value); err != nil {
			c.Logger().Warn("deleting replaced session", "error", err)
		}
	}
	token, err := a.Repo.CreateSession(ctx, user.ID, mw.SessionDuration)
	if err != nil {
		return render(c, 422, views.SignInPage(a.Config, csrf, fmt.Errorf("internal server error: %w", err)))
	}
	mw.SetSessionCookie(c, token, a.Config.SecureCookies)

	return c.Redirect(http.StatusFound, "/")
}

// SignOut ends the session and clears its cookie.
func (a *API) SignOut(c *echo.Context) error {
	if cookie, err := c.Request().Cookie(mw.SessionCookieName); err == nil {
		if err := a.Repo.DeleteSession(c.Request().Context(), cookie.Value); err != nil {
			c.Logger().Warn("deleting session on sign-out", "error", err)
		}
	}
	mw.ClearSessionCookie(c, a.Config.SecureCookies)

	return c.Redirect(http.StatusFound, "/")
}
