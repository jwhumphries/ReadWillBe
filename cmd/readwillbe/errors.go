package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/sirupsen/logrus"
)

// isHTMX reports whether htmx sent the request and wants a fragment.
func isHTMX(c *echo.Context) bool {
	h := c.Request().Header
	return h.Get("HX-Request") == "true" && h.Get("HX-Boosted") != "true"
}

// errorHandler maps errors to responses and logs every 5xx with its cause:
// JSON under /api, a toast event for htmx, and plain text otherwise.
func errorHandler(logger logrus.FieldLogger) echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		code, message := errorStatus(err)
		req := c.Request()
		if code >= http.StatusInternalServerError {
			logger.WithError(err).WithFields(logrus.Fields{
				"status":    code,
				"method":    req.Method,
				"path":      req.URL.Path,
				"requestId": c.Response().Header().Get(echo.HeaderXRequestID),
			}).Error("request failed")
		}
		if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil && resp.Committed {
			return
		}

		var sendErr error
		switch {
		case req.Method == http.MethodHead:
			sendErr = c.NoContent(code)
		case strings.HasPrefix(req.URL.Path, "/api/"):
			sendErr = c.JSON(code, map[string]string{"message": message})
		case isHTMX(c):
			// htmx dispatches HX-Trigger events even on error responses; the
			// React Toaster listens for "toast" on window.
			trigger, _ := json.Marshal(map[string]any{
				"toast": map[string]string{"message": message, "type": "error"},
			})
			c.Response().Header().Set("HX-Trigger", string(trigger))
			sendErr = c.String(code, message)
		default:
			sendErr = c.String(code, message)
		}
		if sendErr != nil {
			logger.WithError(sendErr).Warn("sending error response")
		}
	}
}

func errorStatus(err error) (int, string) {
	var he *echo.HTTPError
	if errors.As(err, &he) && he.Code != 0 {
		if he.Message != "" {
			return he.Code, he.Message
		}
		return he.Code, http.StatusText(he.Code)
	}
	if code := echo.StatusCode(err); code != 0 {
		return code, http.StatusText(code)
	}
	return http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError)
}
