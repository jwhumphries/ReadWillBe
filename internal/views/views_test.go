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

	html := render(t, HistoryPage(Page{}, user, nil))

	mustContain(t, html,
		"<title>History - ReadWillBe</title>",
		`<div class="avatar avatar-placeholder">`, `<span class="text-xl">É</span>`,
		`<a href="/history" class="menu-active">`, `<a href="/dashboard" class="">`,
		`data-name="NotificationBell"`, `action="/auth/sign-out"`,
	)
}

func TestLayoutSignedInWithoutAName(t *testing.T) {
	html := render(t, HistoryPage(Page{}, &model.User{Email: "e@example.com"}, nil))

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

func testUser() *model.User {
	return &model.User{Name: "Testy", Email: "t@example.com"}
}

func TestPlansPage(t *testing.T) {
	zero := render(t, PlansPage(Page{}, testUser(), nil, nil))
	mustContain(t, zero, "<title>Plans - ReadWillBe</title>", `<a href="/plans" class="menu-active">`, "No plans yet", `href="/plans/create-manual"`)
	mustNotContain(t, zero, `id="plans-list"`)

	active := model.Plan{ID: 5, Title: "Psalms", Status: "active", Readings: []model.Reading{
		{ID: 1, Content: "Ps 1", Status: model.StatusCompleted},
		{ID: 2, Content: "Ps 2", Status: model.StatusPending, Date: time.Now().AddDate(0, 0, 3)},
	}}
	failed := model.Plan{ID: 6, Title: "Broken", Status: "failed", ErrorMessage: "bad CSV"}
	html := render(t, PlansPage(Page{}, testUser(), []model.Plan{active, failed}, []model.Plan{{ID: 7, Title: "Done", Status: "active"}}))
	mustContain(t, html,
		`id="plans-list"`, `id="plan-5"`, `href="/plans/5/edit"`, "50%", `value="50"`,
		"✓ Completed", "○ Pending",
		`data-dialog-open="delete_plan_modal_5"`, `<dialog id="delete_plan_modal_5" class="modal"`, `hx-delete="/plans/5"`, `hx-target="body"`,
		"alert-error", "bad CSV", "Completed Plans", `id="plan-7"`,
	)
}

func TestCreatePlanPage(t *testing.T) {
	zero := render(t, CreatePlanPage(Page{}, testUser(), nil))
	mustContain(t, zero, "<title>Create Plan - ReadWillBe</title>", `enctype="multipart/form-data"`, `class="file-input w-full"`, `<label class="input flex items-center gap-2 mb-4">`)
	mustNotContain(t, zero, "alert-error")

	html := render(t, CreatePlanPage(Page{}, testUser(), errors.New("CSV file is required")))
	mustContain(t, html, "alert-error", "CSV file is required")
}

func TestEditPlanPage(t *testing.T) {
	zero := render(t, EditPlanPage(Page{}, testUser(), model.Plan{}, nil))
	mustContain(t, zero, "<title>Edit Plan - ReadWillBe</title>", `action="/plans/0/edit"`, `data-name="PlanEditor"`, `&#34;buttonText&#34;:&#34;Save Changes&#34;`)

	plan := model.Plan{ID: 3, Title: "Psalms", Readings: []model.Reading{{ID: 8, Content: "Ps 1", DateType: model.DateTypeWeek, Date: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}}}
	html := render(t, EditPlanPage(Page{}, testUser(), plan, errors.New("plan title is required")))
	mustContain(t, html, `action="/plans/3/edit"`, `&#34;date&#34;:&#34;2026-W51&#34;`, "alert-error", "plan title is required")
}

func TestManualPlanPage(t *testing.T) {
	zero := render(t, ManualPlanPage(Page{}, testUser(), "", nil, nil))
	mustContain(t, zero, "<title>Create Plan Manually - ReadWillBe</title>", `action="/plans/create-manual"`, `data-props="{&#34;initialTitle&#34;:&#34;&#34;,&#34;initialReadings&#34;:[]}"`)
	mustNotContain(t, zero, "alert-error")

	html := render(t, ManualPlanPage(Page{}, testUser(), "Psalms", []ManualReading{{ID: "1", Date: "2026-12-20", Content: "Ps 1"}}, errors.New("plan title is required")))
	mustContain(t, html, `&#34;initialTitle&#34;:&#34;Psalms&#34;`, "alert-error", "plan title is required")
}

func TestManualPlanForm(t *testing.T) {
	empty := render(t, ManualPlanForm("", nil, nil))
	mustContain(t, empty, `id="manual-plan-form"`, "No readings added yet", `data-tip="Add a title and at least one reading"`, `class="hidden fixed z-[9999] card card-sm bg-base-100 shadow-xl"`)

	html := render(t, ManualPlanForm("Psalms", []ManualReading{{ID: "2", Date: "2026-12-20", Content: "Ps 1"}}, nil))
	mustContain(t, html, `id="reading-2"`, `hx-post="/plans/create-manual"`)
	mustNotContain(t, html, "No readings added yet")

	edit := render(t, ManualReadingRowEdit(ManualReading{ID: "2", Date: "2026-12-20", Content: "Ps 1"}))
	mustContain(t, edit, `hx-put="/plans/draft/reading/2"`, `class="input input-sm w-full"`)
}

func TestCalculateProgress(t *testing.T) {
	done := model.Reading{Status: model.StatusCompleted}
	todo := model.Reading{Status: model.StatusPending}
	for _, tt := range []struct {
		readings []model.Reading
		want     int
	}{
		{nil, 0},
		{[]model.Reading{todo}, 0},
		{[]model.Reading{done, todo, todo}, 33},
		{[]model.Reading{done}, 100},
	} {
		if got := calculateProgress(tt.readings); got != tt.want {
			t.Errorf("calculateProgress(%d readings) = %d, want %d", len(tt.readings), got, tt.want)
		}
	}
}

func TestHistoryPage(t *testing.T) {
	zero := render(t, HistoryPage(Page{}, testUser(), nil))
	mustContain(t, zero, "<title>History - ReadWillBe</title>", "No history yet", `href="/dashboard" class="btn btn-primary"`)

	completed := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	readings := []model.Reading{
		{ID: 4, Content: "Ps <1>", Plan: model.Plan{Title: "Psalms"}, CompletedAt: &completed},
		{ID: 5, Content: "Ps 2", Plan: model.Plan{Title: "Psalms"}},
	}
	html := render(t, HistoryPage(Page{}, testUser(), readings))
	mustContain(t, html, "Ps &lt;1&gt;", "Completed: Dec 14, 2026", `action="/reading/4/uncomplete"`, `action="/reading/5/uncomplete"`)
	mustNotContain(t, html, "No history yet")
}

func TestAccountPage(t *testing.T) {
	zero := render(t, AccountPage(Page{}, &model.User{}))
	mustContain(t, zero, "<title>Account - ReadWillBe</title>", `id="subscription-badge"`, "alert-info", `class="input w-full"`)
	mustNotContain(t, zero, "Email Notifications", "checked")

	page := Page{}
	page.VAPIDPublicKey = "vapid-key"
	page.EmailProvider = "smtp"
	user := testUser()
	user.NotificationsEnabled = true
	user.NotificationTime = "07:30"
	user.NotificationEmail = "n@example.com"
	html := render(t, AccountPage(page, user))
	mustContain(t, html,
		`<a href="/account" class="menu-active">`, `<a href="/account" class="menu-active">`, `data-vapid-key="vapid-key"`, `value="07:30"`, `name="notifications_enabled" checked`,
		"Email Notifications", `value="n@example.com"`, `class="input input-sm w-full"`,
	)
}
