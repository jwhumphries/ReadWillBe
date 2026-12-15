package static

import (
	_ "embed"
	"net/http"
)

//go:embed serviceWorker.js
var serviceWorker []byte

// ServiceWorkerHandler serves the push service worker. It lives outside the
// Vite build because its URL must stay /serviceWorker.js for a root scope,
// and no-cache makes browsers check it for updates on every registration.
func ServiceWorkerHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(serviceWorker)
	})
}
