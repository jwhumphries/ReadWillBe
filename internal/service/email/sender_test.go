package email

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/jwhumphries/readwillbe/internal/config"
)

func TestNewService_SMTPProvider(t *testing.T) {
	svc, err := NewService(config.Config{EmailProvider: "smtp"})

	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if _, ok := svc.(*SMTPService); !ok {
		t.Errorf("NewService(smtp) = %T, want *SMTPService", svc)
	}
}

func TestNewService_ResendProvider(t *testing.T) {
	svc, err := NewService(config.Config{EmailProvider: "resend"})

	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if _, ok := svc.(*ResendService); !ok {
		t.Errorf("NewService(resend) = %T, want *ResendService", svc)
	}
}

func TestNewService_UnknownProviderReturnsError(t *testing.T) {
	svc, err := NewService(config.Config{EmailProvider: "carrier-pigeon"})

	if err == nil {
		t.Fatal("NewService(carrier-pigeon) returned nil error")
	}
	if svc != nil {
		t.Errorf("service = %v, want nil", svc)
	}
}

func TestNewService_EmptyProviderReturnsError(t *testing.T) {
	svc, err := NewService(config.Config{})

	if err == nil {
		t.Fatal("NewService with no provider returned nil error")
	}
	if svc != nil {
		t.Errorf("service = %v, want nil", svc)
	}
}

func TestBuildResendPayload_IncludesEnvelopeFields(t *testing.T) {
	payload, err := buildResendPayload("ReadWillBe <no-reply@example.com>", "reader@example.com",
		"Your readings for today", "<p>hi</p>", "hi")
	if err != nil {
		t.Fatalf("buildResendPayload: %v", err)
	}

	var decoded struct {
		From    string   `json:"from"`
		To      []string `json:"to"`
		Subject string   `json:"subject"`
		HTML    string   `json:"html"`
		Text    string   `json:"text"`
	}
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("payload %s: %v", payload, err)
	}

	if decoded.From != "ReadWillBe <no-reply@example.com>" {
		t.Errorf("from = %q, want %q", decoded.From, "ReadWillBe <no-reply@example.com>")
	}
	if want := []string{"reader@example.com"}; !slices.Equal(decoded.To, want) {
		t.Errorf("to = %q, want %q", decoded.To, want)
	}
	if decoded.Subject != "Your readings for today" {
		t.Errorf("subject = %q, want %q", decoded.Subject, "Your readings for today")
	}
	if decoded.HTML != "<p>hi</p>" {
		t.Errorf("html = %q, want %q", decoded.HTML, "<p>hi</p>")
	}
	if decoded.Text != "hi" {
		t.Errorf("text = %q, want %q", decoded.Text, "hi")
	}
}

// Reading content reaches the payload verbatim, so a control character in a
// plan title has to survive encoding. Go's %q verb renders one as \x01, which
// is not a legal JSON escape and makes Resend reject the whole request.
func TestBuildResendPayload_EncodesControlCharactersAsValidJSON(t *testing.T) {
	payload, err := buildResendPayload("ReadWillBe <no-reply@example.com>", "reader@example.com",
		"Your readings for today", "<p>Chapter\x01One</p>", "Chapter\x01One")
	if err != nil {
		t.Fatalf("buildResendPayload: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("payload %q is not valid JSON: %v", payload, err)
	}

	if got := decoded["html"]; got != "<p>Chapter\x01One</p>" {
		t.Errorf("html = %q, want %q", got, "<p>Chapter\x01One</p>")
	}
	if got := decoded["text"]; got != "Chapter\x01One" {
		t.Errorf("text = %q, want %q", got, "Chapter\x01One")
	}
}

func TestBuildResendPayload_EncodesNonASCIIContent(t *testing.T) {
	payload, err := buildResendPayload("ReadWillBe <no-reply@example.com>", "reader@example.com",
		"Lectures d'aujourd'hui", "<p>Café — Chapitre «un»</p>", "Café — Chapitre «un»")
	if err != nil {
		t.Fatalf("buildResendPayload: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("payload %s: %v", payload, err)
	}

	if got := decoded["text"]; got != "Café — Chapitre «un»" {
		t.Errorf("text = %q, want %q", got, "Café — Chapitre «un»")
	}
	if got := decoded["subject"]; got != "Lectures d'aujourd'hui" {
		t.Errorf("subject = %q, want %q", got, "Lectures d'aujourd'hui")
	}
}
