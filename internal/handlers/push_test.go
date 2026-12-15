package handlers

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"
)

func newPushTestServer(t *testing.T, repo *repository.Repo, user *model.User) *echo.Echo {
	t.Helper()
	api := &API{Logger: slog.New(slog.DiscardHandler), Repo: repo}
	e := echo.New()
	e.HTTPErrorHandler = api.ErrorHandler
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set(mw.UserKey, *user)
			return next(c)
		}
	})
	e.POST("/api/push/subscribe", api.SaveSubscription)
	e.POST("/api/push/unsubscribe", api.RemoveSubscription)
	return e
}

func postJSON(e *echo.Echo, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

const pushSubscribeBody = `{"endpoint":"https://push.example/a","keys":{"p256dh":"cDI1NmRo","auth":"YXV0aA"}}`

func TestPushResubscribeAfterUnsubscribe(t *testing.T) {
	repo := setupTestRepo(t)
	user := createTestUser(t, repo, "push@example.com", "password123")
	e := newPushTestServer(t, repo, user)

	rec := postJSON(e, "/api/push/subscribe", pushSubscribeBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
	}
	rec = postJSON(e, "/api/push/unsubscribe", `{"endpoint":"https://push.example/a"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
	}
	rec = postJSON(e, "/api/push/subscribe", pushSubscribeBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
	}

	count, err := repo.SubscriptionCount(t.Context(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("SubscriptionCount = %d, want 1", count)
	}
}

func TestPushSubscribeTakesOverAnotherUsersEndpoint(t *testing.T) {
	repo := setupTestRepo(t)
	first := createTestUser(t, repo, "first@example.com", "password123")
	second := createTestUser(t, repo, "second@example.com", "password123")

	rec := postJSON(newPushTestServer(t, repo, first), "/api/push/subscribe", pushSubscribeBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
	}
	rec = postJSON(newPushTestServer(t, repo, second), "/api/push/subscribe", pushSubscribeBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
	}

	for user, want := range map[*model.User]int64{first: 0, second: 1} {
		count, err := repo.SubscriptionCount(t.Context(), user.ID)
		if err != nil {
			t.Fatal(err)
		}
		if count != want {
			t.Errorf("%s: SubscriptionCount = %d, want %d", user.Email, count, want)
		}
	}
}
