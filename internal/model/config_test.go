package model

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// An old deployment still sets cookie_secret; it is ignored, not rejected.
func TestConfigFromViper_IgnoresLegacyCookieSecret(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("cookie_secret", "short")

	if _, err := ConfigFromViper(); err != nil {
		t.Fatalf("ConfigFromViper() error = %v, want nil", err)
	}
}

func TestConfig_BaseURL(t *testing.T) {
	tests := []struct {
		name     string
		hostname string
		want     string
	}{
		{
			// The form the Docker and Helm docs tell you to use.
			name:     "https URL is used as given",
			hostname: "https://read.example.com",
			want:     "https://read.example.com",
		},
		{
			// The Helm chart's default, and how the dev server is reached.
			name:     "http URL keeps its scheme",
			hostname: "http://localhost:8080",
			want:     "http://localhost:8080",
		},
		{
			// What the code required before base URLs were accepted, so it has
			// to keep resolving the same way.
			name:     "bare host gains an https scheme",
			hostname: "read.example.com",
			want:     "https://read.example.com",
		},
		{
			name:     "bare host with port gains an https scheme",
			hostname: "read.example.com:8443",
			want:     "https://read.example.com:8443",
		},
		{
			name:     "trailing slash is dropped",
			hostname: "https://read.example.com/",
			want:     "https://read.example.com",
		},
		{
			name:     "surrounding whitespace is dropped",
			hostname: "  https://read.example.com  ",
			want:     "https://read.example.com",
		},
		{
			name:     "scheme is recognised case-insensitively",
			hostname: "HTTPS://read.example.com",
			want:     "HTTPS://read.example.com",
		},
		{
			name:     "empty hostname stays empty",
			hostname: "",
			want:     "",
		},
		{
			name:     "whitespace-only hostname stays empty",
			hostname: "   ",
			want:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Config{Hostname: tt.hostname}.BaseURL()
			if got != tt.want {
				t.Errorf("BaseURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

// The scheme must not be doubled up, which is what made every digest link
// read https://http://localhost:8080/dashboard.
func TestConfig_BaseURLNeverDoublesTheScheme(t *testing.T) {
	for _, hostname := range []string{"http://localhost:8080", "https://read.example.com", "read.example.com"} {
		got := Config{Hostname: hostname}.BaseURL()
		if strings.Count(got, "://") != 1 {
			t.Errorf("BaseURL() = %q, want exactly one scheme separator", got)
		}
	}
}

// emailConfigFromViper runs ConfigFromViper with the given overrides, and returns the validation error.
func emailConfigFromViper(t *testing.T, overrides map[string]string) error {
	t.Helper()

	viper.Reset()
	t.Cleanup(viper.Reset)
	for k, v := range overrides {
		viper.Set(k, v)
	}

	_, err := ConfigFromViper()
	return err
}

// A digest email is mostly links back to the app, so an enabled provider with
// no hostname sends mail whose every link is relative and therefore dead.
func TestConfigFromViper_EmailProviderRequiresHostname(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string]string
		wantErr   bool
	}{
		{
			name: "smtp without hostname is rejected",
			overrides: map[string]string{
				"email_provider": "smtp",
				"smtp_host":      "smtp.example.com",
				"smtp_from":      "ReadWillBe <no-reply@example.com>",
			},
			wantErr: true,
		},
		{
			name: "smtp with hostname is accepted",
			overrides: map[string]string{
				"email_provider": "smtp",
				"smtp_host":      "smtp.example.com",
				"smtp_from":      "ReadWillBe <no-reply@example.com>",
				"hostname":       "https://read.example.com",
			},
			wantErr: false,
		},
		{
			name: "resend without hostname is rejected",
			overrides: map[string]string{
				"email_provider": "resend",
				"resend_api_key": "re_test",
				"resend_from":    "ReadWillBe <no-reply@example.com>",
			},
			wantErr: true,
		},
		{
			name: "whitespace-only hostname is rejected",
			overrides: map[string]string{
				"email_provider": "resend",
				"resend_api_key": "re_test",
				"resend_from":    "ReadWillBe <no-reply@example.com>",
				"hostname":       "   ",
			},
			wantErr: true,
		},
		{
			// Push notifications also want a hostname, but they degrade rather
			// than break without one, so no provider means no requirement.
			name:      "no email provider does not require a hostname",
			overrides: map[string]string{},
			wantErr:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := emailConfigFromViper(t, tt.overrides)
			if tt.wantErr && err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}
