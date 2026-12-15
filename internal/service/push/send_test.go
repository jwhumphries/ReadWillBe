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
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	require.NoError(t, err)
	auth := make([]byte, 16)
	_, err = rand.Read(auth)
	require.NoError(t, err)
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
	require.NoError(t, repo.CreateUser(t.Context(), &user))
	for _, host := range []string{"gone.example", "ok.example", "other.example"} {
		sub := newSubscription(t, user.ID, host)
		require.NoError(t, repo.SaveSubscription(t.Context(), &sub))
		user.PushSubscriptions = append(user.PushSubscriptions, sub)
	}

	vapidPrivate, vapidPublic, err := webpush.GenerateVAPIDKeys()
	require.NoError(t, err)
	cfg := config.Config{VAPIDPublicKey: vapidPublic, VAPIDPrivateKey: vapidPrivate}

	SendPushNotification(t.Context(), slog.New(slog.DiscardHandler), cfg, repo, user)

	assert.Equal(t, []int32{0, 0, 0}, transport.openAtSend, "a response body was still open when the next request was sent")
	assert.Zero(t, transport.open.Load())

	users, err := repo.UsersToNotify(t.Context(), "07:00")
	require.NoError(t, err)
	require.Len(t, users, 1)
	var endpoints []string
	for _, sub := range users[0].PushSubscriptions {
		endpoints = append(endpoints, sub.Endpoint)
	}
	sort.Strings(endpoints)
	assert.Equal(t, []string{"https://ok.example/push", "https://other.example/push"}, endpoints, "the 410 subscription is deleted")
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
	require.NoError(t, repo.SaveSubscription(t.Context(), &sub))

	vapidPrivate, vapidPublic, err := webpush.GenerateVAPIDKeys()
	require.NoError(t, err)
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
