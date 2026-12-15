package main

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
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

	"github.com/jwhumphries/readwillbe/internal/auth"
	"github.com/jwhumphries/readwillbe/internal/cache"
	"github.com/jwhumphries/readwillbe/internal/config"
	"github.com/jwhumphries/readwillbe/internal/handlers"
	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/repository"
	"github.com/jwhumphries/readwillbe/internal/service/push"
	"github.com/jwhumphries/readwillbe/internal/static"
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

	repo, err := repository.Open(cfg.DBPath, logger)
	if err != nil {
		return fmt.Errorf("opening database: %w", err)
	}
	defer func() {
		if err := repo.Close(); err != nil {
			logger.Warn("closing database", "error", err)
		}
	}()

	if cfg.SeedDB {
		if err := seedDatabase(cmd.Context(), logger, repo, appFS); err != nil {
			return fmt.Errorf("seeding database: %w", err)
		}
	}

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	var jobs sync.WaitGroup
	defer func() {
		stop()
		jobs.Wait()
	}()

	jobs.Go(func() { push.RunNotificationWorker(ctx, logger, cfg, repo) })

	jobs.Go(func() { purgeExpiredSessions(ctx, logger, repo) })

	userCache := cache.NewUserCache(5 * time.Minute)
	jobs.Go(func() { userCache.RunCleanup(ctx, 10*time.Minute) })

	assets, err := static.Tags(static.Entries()...)
	if err != nil {
		return fmt.Errorf("frontend assets: %w", err)
	}
	dist, err := static.Dist()
	if err != nil {
		return fmt.Errorf("opening embedded frontend: %w", err)
	}

	api := &handlers.API{
		Logger:    logger,
		Config:    cfg,
		Repo:      repo,
		FS:        appFS,
		UserCache: userCache,
		Hasher:    auth.NewDefaultHasher(),
		Jobs:      handlers.NewJobs(ctx, &jobs),
		Assets:    assets,
	}
	e, err := newServer(api, dist)
	if err != nil {
		return err
	}

	return echo.StartConfig{
		Address:         cfg.Port,
		GracefulTimeout: 10 * time.Second,
		ListenerAddrFunc: func(net.Addr) {
			static.Ready(ctx, logger, cfg.DevReloadURL)
		},
	}.Start(ctx, e)
}

// newServer builds Echo with its middleware and the one route table. dist
// is the Vite build; it has no side effects, so tests build it too.
func newServer(api *handlers.API, dist fs.FS) (*echo.Echo, error) {
	cfg := api.Config
	e := echo.New()
	e.Logger = api.Logger

	assets, err := static.AssetHandler(dist)
	if err != nil {
		return nil, fmt.Errorf("frontend assets: %w", err)
	}
	getOrHead := []string{http.MethodGet, http.MethodHead}
	e.Match(getOrHead, static.Base+"assets/*", echo.WrapHandler(assets))
	e.Match(getOrHead, "/serviceWorker.js", echo.WrapHandler(static.ServiceWorkerHandler()))

	e.HTTPErrorHandler = api.ErrorHandler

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
		ContentSecurityPolicy: "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; img-src 'self' data:; connect-src 'self'",
		ReferrerPolicy:        "strict-origin-when-cross-origin",
	}))
	if !static.Dev {
		e.Use(middleware.GzipWithConfig(middleware.GzipConfig{Level: 5, MinLength: 1400}))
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
			api.Logger.InfoContext(c.Request().Context(), "request", "method", v.Method, "uri", v.URI, "status", v.Status)
			return nil
		},
	}))

	e.Use(mw.UserMiddleware(api.Repo, api.UserCache, cfg))

	e.GET("/", api.DashboardHandler)
	e.GET("/healthz", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	authRateLimiter := middleware.RateLimiter(middleware.NewRateLimiterMemoryStore(float64(rate.Limit(5))))
	generalRateLimiter := middleware.RateLimiter(middleware.NewRateLimiterMemoryStore(float64(rate.Limit(30))))

	e.GET("/auth/sign-in", api.SignIn)
	e.POST("/auth/sign-in", api.SignInWithEmailAndPassword, authRateLimiter)
	if cfg.AllowSignup {
		e.GET("/auth/sign-up", api.SignUp)
		e.POST("/auth/sign-up", api.SignUpWithEmailAndPassword, authRateLimiter)
	}
	e.POST("/auth/sign-out", api.SignOut, generalRateLimiter)

	e.GET("/dashboard", api.DashboardHandler)
	e.GET("/partials/dashboard-stats", api.DashboardStatsPartial)
	e.GET("/history", api.HistoryHandler)
	e.GET("/plans", api.PlansListHandler)
	e.GET("/plans/create", api.CreatePlanForm)
	e.POST("/plans/create", api.CreatePlan, generalRateLimiter)
	e.GET("/plans/create-manual", api.ManualPlanForm)
	e.POST("/plans/create-manual", api.CreateManualPlan, generalRateLimiter)
	e.POST("/plans/draft/title", api.UpdateDraftTitle, generalRateLimiter)
	e.POST("/plans/draft/reading", api.AddDraftReading, generalRateLimiter)
	e.GET("/plans/draft/reading/:id", api.GetDraftReading)
	e.GET("/plans/draft/reading/:id/edit", api.GetDraftReadingEdit)
	e.PUT("/plans/draft/reading/:id", api.UpdateDraftReading, generalRateLimiter)
	e.DELETE("/plans/draft/reading/:id", api.DeleteDraftReading, generalRateLimiter)
	e.DELETE("/plans/draft", api.DeleteDraft, generalRateLimiter)
	e.GET("/plans/:id/edit", api.EditPlanForm)
	e.POST("/plans/:id/edit", api.EditPlan, generalRateLimiter)
	e.POST("/plans/:id/rename", api.RenamePlan, generalRateLimiter)
	e.DELETE("/plans/:id", api.DeletePlan, generalRateLimiter)
	e.DELETE("/plans/:id/readings/:reading_id", api.DeleteReading, generalRateLimiter)
	e.GET("/account", api.AccountHandler)
	e.POST("/account/settings", api.UpdateSettings, generalRateLimiter)
	e.POST("/account/test-email", api.SendTestEmailHandler, generalRateLimiter)

	e.GET("/notifications/count", api.NotificationCount)
	e.GET("/notifications/dropdown", api.NotificationDropdown)

	// JSON API endpoints for React components
	e.GET("/api/notifications/count", api.APINotificationCount)
	e.GET("/api/notifications/readings", api.APINotificationReadings)
	e.GET("/api/plans/:id/status", api.APIPlanStatus)
	e.PUT("/api/plans/draft", api.APISaveDraft, generalRateLimiter)
	e.POST("/api/push/subscribe", api.SaveSubscription, generalRateLimiter)
	e.POST("/api/push/unsubscribe", api.RemoveSubscription, generalRateLimiter)
	e.POST("/api/push/unsubscribe-all", api.RemoveAllSubscriptions, generalRateLimiter)

	e.POST("/reading/:id/complete", api.CompleteReading, generalRateLimiter)
	e.POST("/reading/:id/uncomplete", api.UncompleteReading, generalRateLimiter)
	e.POST("/reading/:id/update", api.UpdateReading, generalRateLimiter)

	return e, nil
}

// purgeExpiredSessions deletes expired session rows at startup and daily until ctx ends.
func purgeExpiredSessions(ctx context.Context, logger *slog.Logger, repo *repository.Repo) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		if err := repo.PurgeExpiredSessions(ctx); err != nil && ctx.Err() == nil {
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
