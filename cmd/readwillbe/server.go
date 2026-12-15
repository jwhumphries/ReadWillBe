package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/pkg/errors"
	"github.com/spf13/afero"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"golang.org/x/time/rate"

	"readwillbe/internal/auth"
	"readwillbe/internal/cache"
	mw "readwillbe/internal/middleware"
	"readwillbe/internal/model"
	"readwillbe/internal/repository"
	"readwillbe/internal/service/push"
	"readwillbe/static"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
)

// render writes into a buffer first, so a render error becomes a clean 500
// through the error handler instead of a truncated page.
func render(ctx *echo.Context, status int, t templ.Component) error {
	var buf bytes.Buffer
	if err := t.Render(ctx.Request().Context(), &buf); err != nil {
		return fmt.Errorf("render: %w", err)
	}
	return ctx.HTMLBlob(status, buf.Bytes())
}

func runServer(cmd *cobra.Command, _ []string) error {
	logger := newLogger(viper.GetString("log_level"))

	tz := viper.GetString("tz")
	if tz != "" {
		loc, err := time.LoadLocation(tz)
		if err != nil {
			return errors.Wrap(err, "failed to load timezone")
		}
		time.Local = loc
	}

	cfg, err := model.ConfigFromViper()
	if err != nil {
		return errors.Wrap(err, "loading config from viper")
	}

	e := echo.New()
	e.Logger = logger

	// Disable caching for static assets in dev mode
	if !cfg.IsProduction() {
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				if strings.HasPrefix(c.Request().URL.Path, "/static/") {
					c.Response().Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
					c.Response().Header().Set("Pragma", "no-cache")
					c.Response().Header().Set("Expires", "0")
				}
				return next(c)
			}
		})
	}

	e.StaticFS("/static", static.FS)
	e.GET("/serviceWorker.js", func(c *echo.Context) error {
		data, readErr := fs.ReadFile(static.FS, "serviceWorker.js")
		if readErr != nil {
			return readErr
		}
		return c.Blob(http.StatusOK, "application/javascript", data)
	})

	e.HTTPErrorHandler = errorHandler(logger)

	e.Use(middleware.RequestID())
	e.Use(middleware.BodyLimit(11 * 1024 * 1024)) // 11MB
	e.Pre(mw.MethodOverride())                    // Must use Pre() to run before routing

	e.Use(middleware.RecoverWithConfig(middleware.RecoverConfig{
		Skipper:           middleware.DefaultSkipper,
		StackSize:         4 << 10,
		DisableStackAll:   false,
		DisablePrintStack: false,
	}))

	e.Use(middleware.SecureWithConfig(middleware.SecureConfig{
		XSSProtection:         "1; mode=block",
		ContentTypeNosniff:    "nosniff",
		XFrameOptions:         "DENY",
		HSTSMaxAge:            31536000,
		ContentSecurityPolicy: "default-src 'self'; script-src 'self' 'unsafe-inline' https://unpkg.com https://cdn.jsdelivr.net; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; img-src 'self' data:; connect-src 'self'",
		ReferrerPolicy:        "strict-origin-when-cross-origin",
	}))
	if cfg.IsProduction() {
		e.Use(middleware.GzipWithConfig(middleware.GzipConfig{
			Level:     5,
			MinLength: 1400,
			Skipper:   middleware.DefaultSkipper,
		}))
	}

	e.Use(middleware.CSRFWithConfig(middleware.CSRFConfig{
		TokenLookup:    "form:_csrf,header:X-CSRF-Token",
		CookiePath:     "/",
		CookieSecure:   cfg.IsProduction(),
		CookieHTTPOnly: false, // Must be false so JavaScript can read the token for AJAX requests
		CookieSameSite: http.SameSiteStrictMode,
		Skipper: func(c *echo.Context) bool {
			return c.Path() == "/healthz"
		},
		ErrorHandler: func(c *echo.Context, _ error) error {
			if cfg.IsProduction() && c.Request().TLS == nil {
				logger.Error("csrf validation failed: secure cookies are enabled (GO_ENV=production) but the request is not https; use https or set GO_ENV to something other than production or prod")
			}
			return echo.NewHTTPError(http.StatusForbidden, "invalid csrf token")
		},
	}))

	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogStatus: true,
		LogURI:    true,
		LogMethod: true,
		Skipper: func(c *echo.Context) bool {
			return c.Request().URL.Path == "/healthz"
		},
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			logger.InfoContext(c.Request().Context(), "request", "method", v.Method, "uri", v.URI, "status", v.Status)
			return nil
		},
	}))

	db, err := gorm.Open(sqlite.Open(cfg.DBPath), &gorm.Config{})
	if err != nil {
		return errors.Wrap(err, "failed to connect database")
	}

	sqlDB, err := db.DB()
	if err != nil {
		return errors.Wrap(err, "failed to get underlying sql.DB")
	}

	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetConnMaxLifetime(time.Hour)

	if err := migrateDB(db); err != nil {
		return errors.Wrap(err, "failed to migrate")
	}

	if cfg.SeedDB {
		appFS := afero.NewOsFs()
		if err := seedDatabase(logger, db, appFS); err != nil {
			return errors.Wrap(err, "seeding database")
		}
	}

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	var jobs sync.WaitGroup
	defer func() {
		stop()
		jobs.Wait()
	}()

	jobs.Go(func() { push.RunNotificationWorker(ctx, logger, cfg, db) })

	jobs.Go(func() { purgeExpiredSessions(ctx, logger, db) })

	userCache := cache.NewUserCache(5 * time.Minute)
	jobs.Go(func() { userCache.RunCleanup(ctx, 10*time.Minute) })
	e.Use(mw.UserMiddleware(db, userCache, cfg))

	appFS := afero.NewOsFs()

	e.GET("/", dashboardHandler(cfg, db))
	e.GET("/healthz", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	authRateLimiter := middleware.RateLimiter(middleware.NewRateLimiterMemoryStore(float64(rate.Limit(5))))
	generalRateLimiter := middleware.RateLimiter(middleware.NewRateLimiterMemoryStore(float64(rate.Limit(30))))

	e.GET("/auth/sign-in", signIn(cfg))
	hasher := auth.NewDefaultHasher()
	e.POST("/auth/sign-in", signInWithEmailAndPassword(db, cfg, hasher), authRateLimiter)
	if cfg.AllowSignup {
		e.GET("/auth/sign-up", signUp(cfg))
		e.POST("/auth/sign-up", signUpWithEmailAndPassword(db, cfg, hasher), authRateLimiter)
	}
	e.POST("/auth/sign-out", signOut(db, cfg), generalRateLimiter)

	e.GET("/dashboard", dashboardHandler(cfg, db))
	e.GET("/partials/dashboard-stats", dashboardStatsPartial(db))
	e.GET("/history", historyHandler(cfg, db))
	e.GET("/plans", plansListHandler(cfg, db))
	e.GET("/plans/create", createPlanForm(cfg, db))
	e.POST("/plans/create", createPlan(appFS, db), generalRateLimiter)
	e.GET("/plans/create-manual", manualPlanForm(cfg, db))
	e.POST("/plans/create-manual", createManualPlan(cfg, db), generalRateLimiter)
	e.POST("/plans/draft/title", updateDraftTitle(db), generalRateLimiter)
	e.POST("/plans/draft/reading", addDraftReading(db), generalRateLimiter)
	e.GET("/plans/draft/reading/:id", getDraftReading(db))
	e.GET("/plans/draft/reading/:id/edit", getDraftReadingEdit(db))
	e.PUT("/plans/draft/reading/:id", updateDraftReading(db), generalRateLimiter)
	e.DELETE("/plans/draft/reading/:id", deleteDraftReading(db), generalRateLimiter)
	e.DELETE("/plans/draft", deleteDraft(db), generalRateLimiter)
	e.GET("/plans/:id/edit", editPlanForm(cfg, db))
	e.POST("/plans/:id/edit", editPlan(cfg, db), generalRateLimiter)
	e.POST("/plans/:id/rename", renamePlan(db), generalRateLimiter)
	e.DELETE("/plans/:id", deletePlan(db), generalRateLimiter)
	e.DELETE("/plans/:id/readings/:reading_id", deleteReading(db), generalRateLimiter)
	e.GET("/account", accountHandler(cfg, db))
	e.POST("/account/settings", updateSettings(db, userCache), generalRateLimiter)
	e.POST("/account/test-email", sendTestEmailHandler(cfg), generalRateLimiter)

	e.GET("/notifications/count", notificationCount(db))
	e.GET("/notifications/dropdown", notificationDropdown(db))

	// JSON API endpoints for React components
	e.GET("/api/notifications/count", apiNotificationCount(db))
	e.GET("/api/notifications/readings", apiNotificationReadings(db))
	e.GET("/api/plans/:id/status", apiPlanStatus(db))
	e.PUT("/plans/draft", apiSaveDraft(db), generalRateLimiter)

	e.POST("/push/subscribe", saveSubscription(db), generalRateLimiter)
	e.POST("/push/unsubscribe", removeSubscription(db), generalRateLimiter)
	e.POST("/push/unsubscribe-all", removeAllSubscriptions(db), generalRateLimiter)

	e.POST("/reading/:id/complete", completeReading(db), generalRateLimiter)
	e.POST("/reading/:id/uncomplete", uncompleteReading(db), generalRateLimiter)
	e.POST("/reading/:id/update", updateReading(db), generalRateLimiter)

	return echo.StartConfig{Address: cfg.Port, GracefulTimeout: 10 * time.Second}.Start(ctx, e)
}

// purgeExpiredSessions deletes expired session rows at startup and daily until ctx ends.
func purgeExpiredSessions(ctx context.Context, logger *slog.Logger, db *gorm.DB) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		if err := repository.PurgeExpiredSessions(db.WithContext(ctx)); err != nil && ctx.Err() == nil {
			logger.Warn("purging expired sessions", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// newLogger returns the process logger, writing JSON to stdout at level.
// An unknown level falls back to info.
func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}
