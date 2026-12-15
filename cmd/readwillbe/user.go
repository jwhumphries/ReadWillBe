package main

import (
	"fmt"
	"net/http"
	"net/mail"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/pkg/errors"
	"gorm.io/gorm"

	"readwillbe/internal/auth"
	"readwillbe/internal/config"
	mw "readwillbe/internal/middleware"
	"readwillbe/internal/model"
	"readwillbe/internal/repository"
	"readwillbe/internal/views"
)

const (
	MaxNameLength     = 255
	MaxEmailLength    = 254
	MinPasswordLength = 12
	MaxPasswordLength = 128
)

func signUp(cfg config.Config) echo.HandlerFunc {
	return func(c *echo.Context) error {
		csrf, _ := c.Get("csrf").(string)
		return render(c, 200, views.SignUpPage(cfg, csrf, nil))
	}
}

func signUpWithEmailAndPassword(db *gorm.DB, cfg config.Config, hasher *auth.Hasher) echo.HandlerFunc {
	return func(c *echo.Context) error {
		name := c.FormValue("name")
		email := c.FormValue("email")
		password := c.FormValue("password")
		csrf, _ := c.Get("csrf").(string)

		if len(name) == 0 || len(name) > MaxNameLength {
			return render(c, 422, views.SignUpPage(cfg, csrf, fmt.Errorf("name must be between 1 and %d characters", MaxNameLength)))
		}

		if len(email) > MaxEmailLength {
			return render(c, 422, views.SignUpPage(cfg, csrf, fmt.Errorf("email must be less than %d characters", MaxEmailLength)))
		}

		parsedEmail, err := mail.ParseAddress(email)
		if err != nil {
			return render(c, 422, views.SignUpPage(cfg, csrf, fmt.Errorf("invalid email address")))
		}
		email = parsedEmail.Address

		if len(password) < MinPasswordLength || len(password) > MaxPasswordLength {
			return render(c, 422, views.SignUpPage(cfg, csrf, fmt.Errorf("password must be between %d and %d characters", MinPasswordLength, MaxPasswordLength)))
		}

		if repository.UserExists(email, db) {
			return render(c, 422, views.SignUpPage(cfg, csrf, fmt.Errorf("email already registered")))
		}

		hash, err := hasher.Hash(password)
		if err != nil {
			return render(c, 422, views.SignUpPage(cfg, csrf, fmt.Errorf("internal server error")))
		}

		user := model.User{
			Name:      name,
			Email:     email,
			Password:  hash,
			CreatedAt: time.Now(),
		}

		if dbErr := repository.CreateUser(db, &user); dbErr != nil {
			wrappedErr := errors.Wrap(dbErr, "Create user error")
			return render(c, 422, views.SignUpPage(cfg, csrf, wrappedErr))
		}

		token, err := repository.CreateSession(db.WithContext(c.Request().Context()), user.ID, mw.SessionDuration)
		if err != nil {
			return render(c, 422, views.SignUpPage(cfg, csrf, errors.Wrap(err, "Internal server error")))
		}
		mw.SetSessionCookie(c, token, cfg.IsProduction())

		return c.Redirect(http.StatusFound, "/")
	}
}

func signIn(cfg config.Config) echo.HandlerFunc {
	return func(c *echo.Context) error {
		csrf, _ := c.Get("csrf").(string)
		return render(c, 200, views.SignInPage(cfg, csrf, nil))
	}
}

func signInWithEmailAndPassword(db *gorm.DB, cfg config.Config, hasher *auth.Hasher) echo.HandlerFunc {
	return func(c *echo.Context) error {
		email := c.FormValue("email")
		password := c.FormValue("password")

		csrf, _ := c.Get("csrf").(string)

		_, err := mail.ParseAddress(email)
		if err != nil {
			hasher.BurnVerify(password)
			return render(c, 422, views.SignInPage(cfg, csrf, fmt.Errorf("invalid email or password")))
		}

		user, dbErr := repository.GetUserByEmail(db, email)
		if dbErr != nil {
			hasher.BurnVerify(password)
			return render(c, 422, views.SignInPage(cfg, csrf, fmt.Errorf("invalid email or password")))
		}

		if user.Password == "" {
			hasher.BurnVerify(password)
			return render(c, 422, views.SignInPage(cfg, csrf, fmt.Errorf("invalid email or password")))
		}

		if !hasher.Verify(password, user.Password) {
			return render(c, 422, views.SignInPage(cfg, csrf, fmt.Errorf("invalid email or password")))
		}

		ctxDB := db.WithContext(c.Request().Context())
		// A fresh token on every sign-in; drop any session this browser held.
		if old, cookieErr := c.Request().Cookie(mw.SessionCookieName); cookieErr == nil {
			_ = repository.DeleteSession(ctxDB, old.Value)
		}
		token, err := repository.CreateSession(ctxDB, user.ID, mw.SessionDuration)
		if err != nil {
			return render(c, 422, views.SignInPage(cfg, csrf, errors.Wrap(err, "Internal server error")))
		}
		mw.SetSessionCookie(c, token, cfg.IsProduction())

		return c.Redirect(http.StatusFound, "/")
	}
}

func signOut(db *gorm.DB, cfg config.Config) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if cookie, err := c.Request().Cookie(mw.SessionCookieName); err == nil {
			if err := repository.DeleteSession(db.WithContext(c.Request().Context()), cookie.Value); err != nil {
				c.Logger().Warn("deleting session on sign-out", "error", err)
			}
		}
		mw.ClearSessionCookie(c, cfg.IsProduction())

		return c.Redirect(http.StatusFound, "/")
	}
}
