package push

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/jwhumphries/readwillbe/internal/config"
	"github.com/jwhumphries/readwillbe/internal/model"
)

type trackedBody struct {
	io.Reader
	open *atomic.Int32
}

func (b trackedBody) Close() error {
	b.open.Add(-1)
	return nil
}

type bodyTrackingTransport struct {
	open         atomic.Int32
	openAtSend   []int32
	statusByHost map[string]int
}

func (tr *bodyTrackingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr.openAtSend = append(tr.openAtSend, tr.open.Load())
	tr.open.Add(1)
	return &http.Response{
		StatusCode: tr.statusByHost[req.URL.Host],
		Body:       trackedBody{Reader: strings.NewReader(""), open: &tr.open},
		Request:    req,
	}, nil
}

func newSubscription(t *testing.T, userID uint, host string) model.PushSubscription {
	t.Helper()
	return newSubscriptionAt(t, userID, fmt.Sprintf("https://%s/push", host))
}

func newSubscriptionAt(t *testing.T, userID uint, endpoint string) model.PushSubscription {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	auth := make([]byte, 16)
	if _, err := rand.Read(auth); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return model.PushSubscription{
		UserID:   userID,
		Endpoint: endpoint,
		P256DH:   base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(auth),
	}
}

func TestSendPushNotification_ClosesEachBodyBeforeNextSend(t *testing.T) {
	transport := &bodyTrackingTransport{statusByHost: map[string]int{
		"gone.example":  http.StatusGone,
		"ok.example":    http.StatusCreated,
		"other.example": http.StatusCreated,
	}}
	orig := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = orig })

	repo := setupTestRepo(t)
	user := model.User{Email: "reader@example.com", NotificationsEnabled: true, NotificationTime: "07:00"}
	if err := repo.CreateUser(t.Context(), &user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	for _, host := range []string{"gone.example", "ok.example", "other.example"} {
		sub := newSubscription(t, user.ID, host)
		if err := repo.SaveSubscription(t.Context(), &sub); err != nil {
			t.Fatalf("SaveSubscription(%s): %v", host, err)
		}
		user.PushSubscriptions = append(user.PushSubscriptions, sub)
	}

	vapidPrivate, vapidPublic, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("GenerateVAPIDKeys: %v", err)
	}
	cfg := config.Config{VAPIDPublicKey: vapidPublic, VAPIDPrivateKey: vapidPrivate}

	SendPushNotification(t.Context(), slog.New(slog.DiscardHandler), cfg, repo, user)

	if want := []int32{0, 0, 0}; !slices.Equal(transport.openAtSend, want) {
		t.Errorf("a response body was still open when the next request was sent: open at send = %v, want %v", transport.openAtSend, want)
	}
	if open := transport.open.Load(); open != 0 {
		t.Errorf("open bodies = %d, want 0", open)
	}

	users, err := repo.UsersToNotify(t.Context(), "07:00")
	if err != nil {
		t.Fatalf("UsersToNotify: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("len(users) = %d, want 1", len(users))
	}
	var endpoints []string
	for _, sub := range users[0].PushSubscriptions {
		endpoints = append(endpoints, sub.Endpoint)
	}
	slices.Sort(endpoints)
	if want := []string{"https://ok.example/push", "https://other.example/push"}; !slices.Equal(endpoints, want) {
		t.Errorf("the 410 subscription is deleted: endpoints = %v, want %v", endpoints, want)
	}
}

func TestProcessNotifications_StopsWhenCancelledDuringHungPush(t *testing.T) {
	received := make(chan struct{}, 1)
	release := make(chan struct{})
	gateway := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		received <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(gateway.Close)
	t.Cleanup(func() { close(release) })

	repo := setupTestRepo(t)
	user := &model.User{Email: "reader@example.com", NotificationsEnabled: true, NotificationTime: "07:00"}
	createUserWithReadingDueToday(t, repo, user)
	sub := newSubscriptionAt(t, user.ID, gateway.URL+"/push")
	if err := repo.SaveSubscription(t.Context(), &sub); err != nil {
		t.Fatalf("SaveSubscription: %v", err)
	}

	vapidPrivate, vapidPublic, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("GenerateVAPIDKeys: %v", err)
	}
	cfg := config.Config{VAPIDPublicKey: vapidPublic, VAPIDPrivateKey: vapidPrivate}

	now := atClock(t, "07:00")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		processNotifications(ctx, slog.New(slog.DiscardHandler), cfg, repo, nil, true, now)
		close(done)
	}()

	select {
	case <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("push gateway never received the request")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("notification pass did not return after its context was cancelled")
	}
}
