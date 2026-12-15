package push

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"readwillbe/internal/model"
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
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	auth := make([]byte, 16)
	_, err = rand.Read(auth)
	require.NoError(t, err)
	return model.PushSubscription{
		UserID:   userID,
		Endpoint: fmt.Sprintf("https://%s/push", host),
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

	db := setupTestDB(t)
	user := model.User{Email: "reader@example.com"}
	require.NoError(t, db.Create(&user).Error)
	for _, host := range []string{"gone.example", "ok.example", "other.example"} {
		sub := newSubscription(t, user.ID, host)
		require.NoError(t, db.Create(&sub).Error)
		user.PushSubscriptions = append(user.PushSubscriptions, sub)
	}

	vapidPrivate, vapidPublic, err := webpush.GenerateVAPIDKeys()
	require.NoError(t, err)
	cfg := model.Config{VAPIDPublicKey: vapidPublic, VAPIDPrivateKey: vapidPrivate}

	SendPushNotification(cfg, db, user)

	assert.Equal(t, []int32{0, 0, 0}, transport.openAtSend, "a response body was still open when the next request was sent")
	assert.Zero(t, transport.open.Load())

	var endpoints []string
	require.NoError(t, db.Model(&model.PushSubscription{}).Order("endpoint").Pluck("endpoint", &endpoints).Error)
	assert.Equal(t, []string{"https://ok.example/push", "https://other.example/push"}, endpoints, "the 410 subscription is deleted")
}
