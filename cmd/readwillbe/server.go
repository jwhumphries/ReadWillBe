package main

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/spf13/afero"
	"github.com/spf13/cobra"
	"golang.org/x/time/rate"

	"readwillbe/internal/auth"
	"readwillbe/internal/cache"
	"readwillbe/internal/config"
	"readwillbe/internal/handlers"
	mw "readwillbe/internal/middleware"
	"readwillbe/internal/repository"
	"readwillbe/internal/service/push"
	"readwillbe/static"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
)

// csrfLookup is where the CSRF middleware finds the submitted token.
const csrfLookup = "form:_csrf,header:X-CSRF-Token"

func runServer(cmd *cobra.Command, appFS afero.Fs, cfgFile string) error {
	cfg, err := config.Load(appFS, cfgFile, cmd.Flags())
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	logger := newLogger(cfg.Level())

	if cfg.TZ != "" {
		loc, err := time.LoadLocation(cfg.TZ)
		if err != nil {
			return fmt.Errorf("loading timezone: %w", err)
		}
		time.Local = loc
	}

	e := echo.New()
	e.Logger = logger

	if m := staticCacheMiddleware(); m != nil {
		e.Use(m)
	}

	e.StaticFS("/static", static.FS)
	e.GET("/serviceWorker.js", func(c *echo.Context) error {
		data, readErr := fs.ReadFile(static.FS, "serviceWorker.js")
		if readErr != nil {
			return readErr
		}
		return c.Blob(http.StatusOK, "application/javascript", data)
	})

	e.HTTPErrorHandler = handlers.ErrorHandler(logger)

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
	if m := compressionMiddleware(); m != nil {
		e.Use(m)
	}

	e.Use(middleware.CSRFWithConfig(middleware.CSRFConfig{
		TokenLookup:    csrfLookup,
		CookiePath:     "/",
		CookieSecure:   cfg.SecureCookies,
		CookieHTTPOnly: false, // Must be false so JavaScript can read the token for AJAX requests
		CookieSameSite: http.SameSiteStrictMode,
		Skipper: func(c *echo.Context) bool {
			return c.Path() == "/healthz"
		},
		ErrorHandler: func(_ *echo.Context, _ error) error {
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
		return fmt.Errorf("opening database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("getting underlying sql.DB: %w", err)
	}

	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetConnMaxLifetime(time.Hour)

	if err := migrateDB(db); err != nil {
		return fmt.Errorf("migrating database: %w", err)
	}

	if cfg.SeedDB {
		if err := seedDatabase(logger, db, appFS); err != nil {
			return fmt.Errorf("seeding database: %w", err)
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

	e.GET("/", handlers.DashboardHandler(cfg, db))
	e.GET("/healthz", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	authRateLimiter := middleware.RateLimiter(middleware.NewRateLimiterMemoryStore(float64(rate.Limit(5))))
	generalRateLimiter := middleware.RateLimiter(middleware.NewRateLimiterMemoryStore(float64(rate.Limit(30))))

	e.GET("/auth/sign-in", handlers.SignIn(cfg))
	hasher := auth.NewDefaultHasher()
	e.POST("/auth/sign-in", handlers.SignInWithEmailAndPassword(db, cfg, hasher), authRateLimiter)
	if cfg.AllowSignup {
		e.GET("/auth/sign-up", handlers.SignUp(cfg))
		e.POST("/auth/sign-up", handlers.SignUpWithEmailAndPassword(db, cfg, hasher), authRateLimiter)
	}
	e.POST("/auth/sign-out", handlers.SignOut(db, cfg), generalRateLimiter)

	e.GET("/dashboard", handlers.DashboardHandler(cfg, db))
	e.GET("/partials/dashboard-stats", handlers.DashboardStatsPartial(db))
	e.GET("/history", handlers.HistoryHandler(cfg, db))
	e.GET("/plans", handlers.PlansListHandler(cfg, db))
	e.GET("/plans/create", handlers.CreatePlanForm(cfg, db))
	e.POST("/plans/create", handlers.CreatePlan(appFS, db), generalRateLimiter)
	e.GET("/plans/create-manual", handlers.ManualPlanForm(cfg, db))
	e.POST("/plans/create-manual", handlers.CreateManualPlan(cfg, db), generalRateLimiter)
	e.POST("/plans/draft/title", handlers.UpdateDraftTitle(db), generalRateLimiter)
	e.POST("/plans/draft/reading", handlers.AddDraftReading(db), generalRateLimiter)
	e.GET("/plans/draft/reading/:id", handlers.GetDraftReading(db))
	e.GET("/plans/draft/reading/:id/edit", handlers.GetDraftReadingEdit(db))
	e.PUT("/plans/draft/reading/:id", handlers.UpdateDraftReading(db), generalRateLimiter)
	e.DELETE("/plans/draft/reading/:id", handlers.DeleteDraftReading(db), generalRateLimiter)
	e.DELETE("/plans/draft", handlers.DeleteDraft(db), generalRateLimiter)
	e.GET("/plans/:id/edit", handlers.EditPlanForm(cfg, db))
	e.POST("/plans/:id/edit", handlers.EditPlan(cfg, db), generalRateLimiter)
	e.POST("/plans/:id/rename", handlers.RenamePlan(db), generalRateLimiter)
	e.DELETE("/plans/:id", handlers.DeletePlan(db), generalRateLimiter)
	e.DELETE("/plans/:id/readings/:reading_id", handlers.DeleteReading(db), generalRateLimiter)
	e.GET("/account", handlers.AccountHandler(cfg, db))
	e.POST("/account/settings", handlers.UpdateSettings(db, userCache), generalRateLimiter)
	e.POST("/account/test-email", handlers.SendTestEmailHandler(cfg), generalRateLimiter)

	e.GET("/notifications/count", handlers.NotificationCount(db))
	e.GET("/notifications/dropdown", handlers.NotificationDropdown(db))

	// JSON API endpoints for React components
	e.GET("/api/notifications/count", handlers.APINotificationCount(db))
	e.GET("/api/notifications/readings", handlers.APINotificationReadings(db))
	e.GET("/api/plans/:id/status", handlers.APIPlanStatus(db))
	e.PUT("/plans/draft", handlers.APISaveDraft(db), generalRateLimiter)

	e.POST("/push/subscribe", handlers.SaveSubscription(db), generalRateLimiter)
	e.POST("/push/unsubscribe", handlers.RemoveSubscription(db), generalRateLimiter)
	e.POST("/push/unsubscribe-all", handlers.RemoveAllSubscriptions(db), generalRateLimiter)

	e.POST("/reading/:id/complete", handlers.CompleteReading(db), generalRateLimiter)
	e.POST("/reading/:id/uncomplete", handlers.UncompleteReading(db), generalRateLimiter)
	e.POST("/reading/:id/update", handlers.UpdateReading(db), generalRateLimiter)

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
func newLogger(level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}
