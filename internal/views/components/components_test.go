package components

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func render(t *testing.T, c templ.Component) string {
	t.Helper()
	var sb strings.Builder
	if err := c.Render(t.Context(), &sb); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return sb.String()
}

func mustContain(t *testing.T, html string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Fatalf("output does not contain %q:\n%s", want, html)
		}
	}
}

func TestAlert(t *testing.T) {
	tests := []struct {
		level Level
		class string
		icon  string
	}{
		{LevelInfo, `class="alert alert-info `, "stroke-info-content"},
		{LevelSuccess, `class="alert alert-success `, "stroke-success-content"},
		{LevelWarning, `class="alert alert-warning `, "stroke-warning-content"},
		{LevelError, `class="alert alert-error mt-2"`, "stroke-error-content"},
	}
	for _, tt := range tests {
		t.Run(string(tt.level), func(t *testing.T) {
			p := AlertProps{Level: tt.level, Message: "<hi>"}
			if tt.level == LevelError {
				p.Class = "mt-2"
			}

			html := render(t, Alert(p))

			mustContain(t, html, tt.class, tt.icon, "<span>&lt;hi&gt;</span>", `role="alert"`)
		})
	}
}
