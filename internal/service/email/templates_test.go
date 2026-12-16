package email

import (
	"strings"
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func dailyReading(planTitle, content string, date time.Time, status model.ReadingStatus) model.Reading {
	return model.Reading{
		Plan:     model.Plan{Title: planTitle},
		Date:     date,
		DateType: model.DateTypeDay,
		Content:  content,
		Status:   status,
	}
}

func TestRenderDailyDigestEmail_IncludesReadingsAndGreeting(t *testing.T) {
	user := model.User{Name: "Ada", Email: "ada@example.com"}
	readings := []model.Reading{
		dailyReading("War and Peace", "Chapter 1", time.Now(), model.StatusPending),
	}

	html, text := RenderDailyDigestEmail(user, readings, "https://read.example.com")

	for _, body := range []string{html, text} {
		assertContains(t, body, "Ada")
		assertContains(t, body, "War and Peace")
		assertContains(t, body, "Chapter 1")
	}
}

func TestRenderDailyDigestEmail_BuildsLinksFromBaseURL(t *testing.T) {
	html, text := RenderDailyDigestEmail(model.User{Name: "Ada"}, nil, "https://read.example.com")

	assertContains(t, html, "https://read.example.com/dashboard")
	assertContains(t, html, "https://read.example.com/account")
	assertContains(t, text, "https://read.example.com/dashboard")
}

// The base URL carries its own scheme, so the renderer must not add one.
func TestRenderDailyDigestEmail_PreservesBaseURLScheme(t *testing.T) {
	html, _ := RenderDailyDigestEmail(model.User{Name: "Ada"}, nil, "http://localhost:8080")

	assertContains(t, html, "http://localhost:8080/dashboard")
	assertNotContains(t, html, "https://http://")
}

func TestRenderDailyDigestEmail_FlagsOverdueReadings(t *testing.T) {
	twoDaysAgo := time.Now().AddDate(0, 0, -2)
	readings := []model.Reading{
		dailyReading("War and Peace", "Chapter 1", twoDaysAgo, model.StatusPending),
		dailyReading("Moby Dick", "Chapter 2", time.Now(), model.StatusPending),
	}

	html, _ := RenderDailyDigestEmail(model.User{Name: "Ada"}, readings, "https://read.example.com")

	assertContains(t, html, "1 overdue reading(s)")
}

func TestRenderDailyDigestEmail_OmitsOverdueBannerWhenNoneOverdue(t *testing.T) {
	readings := []model.Reading{
		dailyReading("Moby Dick", "Chapter 2", time.Now(), model.StatusPending),
	}

	html, _ := RenderDailyDigestEmail(model.User{Name: "Ada"}, readings, "https://read.example.com")

	assertNotContains(t, html, "overdue reading(s)")
}

// Plan titles and reading content are user-supplied, so they must not be able
// to inject markup into the HTML body.
func TestRenderDailyDigestEmail_EscapesUserSuppliedContent(t *testing.T) {
	readings := []model.Reading{
		dailyReading("<script>alert(1)</script>", "Chapter 1", time.Now(), model.StatusPending),
	}

	html, _ := RenderDailyDigestEmail(model.User{Name: "Ada"}, readings, "https://read.example.com")

	assertNotContains(t, html, "<script>alert(1)</script>")
}

func TestRenderDailyDigestEmail_ProducesBothBodies(t *testing.T) {
	html, text := RenderDailyDigestEmail(model.User{Name: "Ada"}, nil, "https://read.example.com")

	if html == "" {
		t.Fatal("html body is empty")
	}
	if text == "" {
		t.Fatal("text body is empty")
	}
	if !strings.HasPrefix(strings.TrimSpace(html), "<!DOCTYPE html>") {
		t.Errorf("html body does not start with <!DOCTYPE html>: %.60q", html)
	}
	assertNotContains(t, text, "<td")
}

func TestRenderTestEmail_ProducesBothBodies(t *testing.T) {
	html, text := RenderTestEmail()

	if html == "" {
		t.Fatal("html body is empty")
	}
	if text == "" {
		t.Fatal("text body is empty")
	}
	assertContains(t, html, "ReadWillBe")
	assertContains(t, text, "ReadWillBe")
}

func assertContains(t *testing.T, body, want string) {
	t.Helper()
	if !strings.Contains(body, want) {
		t.Errorf("body does not contain %q:\n%s", want, body)
	}
}

func assertNotContains(t *testing.T, body, unwanted string) {
	t.Helper()
	if strings.Contains(body, unwanted) {
		t.Errorf("body contains %q:\n%s", unwanted, body)
	}
}
