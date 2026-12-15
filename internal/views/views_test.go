package views

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"

	"github.com/jwhumphries/readwillbe/internal/model"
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

func mustNotContain(t *testing.T, html string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(html, u) {
			t.Fatalf("output contains %q:\n%s", u, html)
		}
	}
}

func TestIslandNeedsAFallback(t *testing.T) {
	err := island("X", struct{}{}, nil).Render(t.Context(), io.Discard)

	if err == nil || !strings.Contains(err.Error(), "fallback is required") {
		t.Fatalf("Render error = %v, want the missing fallback reported", err)
	}
}

func TestIslandReportsUnmarshalableProps(t *testing.T) {
	err := island("X", func() {}, templ.NopComponent).Render(t.Context(), io.Discard)

	if err == nil || !strings.Contains(err.Error(), "island X props") {
		t.Fatalf("Render error = %v, want the props error reported", err)
	}
}

func TestPasswordInputIsland(t *testing.T) {
	html := render(t, PasswordInput(PasswordInputProps{ID: "pw", Name: "password", Required: true, Placeholder: "<p>"}))

	mustContain(t, html,
		`<react-island data-name="PasswordInput" data-props="{&#34;id&#34;:&#34;pw&#34;,&#34;name&#34;:&#34;password&#34;,&#34;required&#34;:true,&#34;placeholder&#34;:&#34;\u003cp\u003e&#34;}">`,
		`<input id="pw" type="password" name="password" required placeholder="&lt;p&gt;" class="grow">`,
	)
}

func TestNotificationBellIsland(t *testing.T) {
	html := render(t, NotificationBell(NotificationBellProps{InitialCount: 3}))

	mustContain(t, html, `data-props="{&#34;initialCount&#34;:3}"`, `aria-label="Notifications"`)
}

func TestPlanEditorIsland(t *testing.T) {
	html := render(t, PlanEditor(PlanEditorProps{
		InitialTitle:    "Psalms",
		InitialReadings: draftEditorReadings([]ManualReading{{ID: "1", Date: "2026-12-20", Content: "Ps 1"}}),
	}))

	mustContain(t, html, `{&#34;initialTitle&#34;:&#34;Psalms&#34;,&#34;initialReadings&#34;:[{&#34;id&#34;:&#34;1&#34;,&#34;date&#34;:&#34;2026-12-20&#34;,&#34;content&#34;:&#34;Ps 1&#34;}]}`, "loading-spinner")
	mustNotContain(t, html, "buttonText", "dateType")
}

func TestPlanEditorReadingsFormatEachDateType(t *testing.T) {
	d := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	got := planEditorReadings([]model.Reading{
		{ID: 1, Date: d, DateType: model.DateTypeDay, Content: "a"},
		{ID: 2, Date: d, DateType: model.DateTypeWeek, Content: "b"},
		{ID: 3, Date: d, DateType: model.DateTypeMonth, Content: "c"},
	})

	want := []PlanEditorReading{
		{ID: "1", Date: "2026-12-15", DateType: "day", Content: "a"},
		{ID: "2", Date: "2026-W51", DateType: "week", Content: "b"},
		{ID: "3", Date: "December 2026", DateType: "month", Content: "c"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("planEditorReadings = %+v, want %+v", got, want)
	}
}

func TestLayoutSignedIn(t *testing.T) {
	user := &model.User{Name: "Élodie", Email: "e@example.com"}

	html := render(t, History(Page{}, user, nil))

	mustContain(t, html,
		"<title>History - ReadWillBe</title>",
		`<div class="avatar avatar-placeholder">`, `<span class="text-xl">É</span>`,
		`<a href="/history" class="menu-active">`, `<a href="/dashboard" class="">`,
		`data-name="NotificationBell"`, `action="/auth/sign-out"`,
	)
}

func TestLayoutSignedInWithoutAName(t *testing.T) {
	html := render(t, History(Page{}, &model.User{Email: "e@example.com"}, nil))

	mustContain(t, html, `<span class="text-xl"></span>`)
}

func TestLayoutSignedOut(t *testing.T) {
	html := render(t, SignInPage(Page{}, "", nil))

	mustContain(t, html, "<!doctype html>", `<main class="flex-1 flex flex-col">`)
	mustNotContain(t, html, "drawer", "<script")
}

func TestSignInPage(t *testing.T) {
	zero := render(t, SignInPage(Page{}, "", nil))
	mustContain(t, zero, "<title>Sign In - ReadWillBe</title>", `<input type="hidden" name="_csrf" value="">`, `class="input w-full"`, `data-name="PasswordInput"`)
	mustNotContain(t, zero, "alert-error", "/auth/sign-up")

	page := Page{}
	page.AllowSignup = true
	html := render(t, SignInPage(page, "tok", errors.New("invalid email or password")))
	mustContain(t, html, `value="tok"`, "alert-error", "invalid email or password", `href="/auth/sign-up"`)
}

func TestSignUpPage(t *testing.T) {
	zero := render(t, SignUpPage(Page{}, "", nil))
	mustContain(t, zero, "<title>Sign Up - ReadWillBe</title>", `id="signup-name"`, `data-name="PasswordInput"`, `href="/auth/sign-in"`)
	mustNotContain(t, zero, "alert-error")

	html := render(t, SignUpPage(Page{}, "tok", errors.New("email already registered")))
	mustContain(t, html, `value="tok"`, "alert-error", "email already registered")
}

func TestDashboardPage(t *testing.T) {
	user := &model.User{Name: "T", Email: "t@example.com"}
	zero := render(t, DashboardPage(Page{}, user, nil, 0, 0))
	mustContain(t, zero, "<title>Dashboard - ReadWillBe</title>", `<a href="/dashboard" class="menu-active">`, `data-props="{&#34;planGroups&#34;:[]}"`, `<div class="stat-value text-2xl">0</div>`)

	groups := []model.PlanGroup{{
		Plan:     model.Plan{ID: 4, Title: "Psalms"},
		Readings: []model.Reading{{ID: 9, Content: "Ps 1", Status: model.StatusPending, Date: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)}},
	}}
	html := render(t, DashboardPage(Page{}, user, groups, 3, 12))
	mustContain(t, html,
		`<div class="stat-value text-2xl">3</div>`, `<div class="stat-value text-2xl">12</div>`,
		`{&#34;plan&#34;:{&#34;id&#34;:4,&#34;title&#34;:&#34;Psalms&#34;}`, `&#34;id&#34;:9`, `&#34;status&#34;:&#34;pending&#34;`,
	)
}

func TestDashboardStats(t *testing.T) {
	html := render(t, DashboardStats(1, 2))

	mustContain(t, html, `id="dashboard-stats"`, `hx-get="/partials/dashboard-stats"`, `hx-trigger="stats-updated from:body"`)
	mustNotContain(t, html, "<html")
}
