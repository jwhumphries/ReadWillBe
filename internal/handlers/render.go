// Package handlers holds the HTTP handlers, the render helper and the central
// error handler. cmd/readwillbe wires them into the route table.
package handlers

import (
	"bytes"
	"fmt"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"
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
