package components

import (
	"context"
	"io"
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

func TestConfirmModal(t *testing.T) {
	icon := templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "<svg></svg>")
		return err
	})
	p := ConfirmModalProps{
		ID:           "delete-1",
		TriggerLabel: "Delete",
		TriggerClass: "btn-error",
		TriggerIcon:  icon,
		Title:        "Delete Plan",
		Message:      "Sure?",
		ConfirmLabel: "Delete",
		ConfirmAttrs: templ.Attributes{"hx-delete": "/plans/1", "hx-target": "body"},
	}

	html := render(t, ConfirmModalTrigger(p)) + render(t, ConfirmModal(p))

	mustContain(t, html,
		`<button type="button" class="btn btn-sm gap-2 btn-error" data-dialog-open="delete-1"><svg></svg>`,
		`<dialog id="delete-1" class="modal" aria-labelledby="delete-1-title">`,
		`<h3 id="delete-1-title" class="font-bold text-lg">Delete Plan</h3>`,
		`<p class="py-4">Sure?</p>`,
		`<form method="dialog"><button type="submit" class="btn">Cancel</button></form>`,
		`hx-delete="/plans/1"`, `hx-target="body"`,
	)
	if strings.Contains(render(t, ConfirmModal(ConfirmModalProps{ID: "x"})), `class="py-4"`) {
		t.Fatal("an empty message rendered a paragraph")
	}
}
