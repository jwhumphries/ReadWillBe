package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/afero"
	"github.com/spf13/pflag"
)

// loadWithEnv runs Load on an empty filesystem with only the given
// READWILLBE_* variables (keys without the prefix) set.
func loadWithEnv(t *testing.T, env map[string]string) (Config, error) {
	t.Helper()
	for k, v := range env {
		t.Setenv(EnvPrefix+"_"+strings.ToUpper(k), v)
	}
	return Load(afero.NewMemMapFs(), "", nil)
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := loadWithEnv(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Config{
		Port:        ":8080",
		LogLevel:    "info",
		DBPath:      "./tmp/readwillbe.db",
		AllowSignup: true,
		SMTPPort:    587,
		SMTPTLS:     "starttls",
	}
	if !equal(cfg, want) {
		t.Fatalf("Load = %+v, want %+v", cfg, want)
	}
}

func TestLoadEnvironment(t *testing.T) {
	cfg, err := loadWithEnv(t, map[string]string{
		"port":              ":9000",
		"log_level":         "debug",
		"db_path":           "/data/readwillbe.db",
		"allow_signup":      "false",
		"seed_db":           "true",
		"tz":                "America/Chicago",
		"vapid_public_key":  "pub",
		"vapid_private_key": "priv",
		"hostname":          "https://read.example.com",
		"secure_cookies":    "true",
		"dev_reload_url":    "http://vite:5173/__dev/reload",
		"email_provider":    "SMTP",
		"smtp_host":         "smtp.example.com",
		"smtp_port":         "465",
		"smtp_username":     "user",
		"smtp_password":     "pass",
		"smtp_from":         "ReadWillBe <no-reply@example.com>",
		"smtp_tls":          "TLS",
		"resend_api_key":    "re_test",
		"resend_from":       "ReadWillBe <r@example.com>",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Config{
		Port:            ":9000",
		LogLevel:        "debug",
		DBPath:          "/data/readwillbe.db",
		SeedDB:          true,
		TZ:              "America/Chicago",
		VAPIDPublicKey:  "pub",
		VAPIDPrivateKey: "priv",
		Hostname:        "https://read.example.com",
		SecureCookies:   true,
		DevReloadURL:    "http://vite:5173/__dev/reload",
		EmailProvider:   "smtp",
		SMTPHost:        "smtp.example.com",
		SMTPPort:        465,
		SMTPUsername:    "user",
		SMTPPassword:    "pass",
		SMTPFrom:        "ReadWillBe <no-reply@example.com>",
		SMTPTLS:         "tls",
		ResendAPIKey:    "re_test",
		ResendFrom:      "ReadWillBe <r@example.com>",
	}
	if !equal(cfg, want) {
		t.Fatalf("Load = %+v, want %+v", cfg, want)
	}
	if cfg.Level().String() != "DEBUG" {
		t.Fatalf("Level = %v, want DEBUG", cfg.Level())
	}
}

func TestLoadPortGainsColon(t *testing.T) {
	cfg, err := loadWithEnv(t, map[string]string{"port": "3000"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != ":3000" {
		t.Fatalf("Port = %q, want :3000", cfg.Port)
	}
}

func TestLoadYAMLThenEnvThenFlags(t *testing.T) {
	yaml := "port: '3000'\nlog_level: warn\ndb_path: ./x.db\nallow_signup: false\nsecure_cookies: true\n"
	fsys := afero.NewMemMapFs()
	path, err := filepath.Abs("readwillbe.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := afero.WriteFile(fsys, path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("READWILLBE_LOG_LEVEL", "error")
	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	flags.String("port", "", "")
	flags.String("log-level", "", "")
	if err := flags.Parse([]string{"--port", "7000"}); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(fsys, "", flags)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != ":7000" || cfg.LogLevel != "error" || cfg.DBPath != "./x.db" || cfg.AllowSignup || !cfg.SecureCookies {
		t.Fatalf("Load = %+v, want port :7000 from the flag, log_level error from env, db_path, allow_signup and secure_cookies from yaml", cfg)
	}
	if cfg.File == "" {
		t.Fatal("File is empty, want the yaml file that was read")
	}
}

func TestLoadExplicitFileMustExist(t *testing.T) {
	if _, err := Load(afero.NewMemMapFs(), "/etc/readwillbe/missing.yaml", nil); err == nil {
		t.Fatal("Load of a missing --config file succeeded, want an error")
	}
}

func TestLoadRejectsBadLogLevel(t *testing.T) {
	_, err := loadWithEnv(t, map[string]string{"log_level": "loud"})
	if err == nil || !strings.Contains(err.Error(), `log_level "loud"`) {
		t.Fatalf("Load error = %v, want a log_level error", err)
	}
}

func TestReadDoesNotValidate(t *testing.T) {
	t.Setenv("READWILLBE_LOG_LEVEL", "loud")
	cfg, err := Read(afero.NewMemMapFs(), "", nil)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if cfg.LogLevel != "loud" {
		t.Fatalf("LogLevel = %q, want loud", cfg.LogLevel)
	}
}

func TestLoadEmailProviderRules(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{name: "unknown provider", env: map[string]string{"email_provider": "pigeon"}, wantErr: "email_provider must be"},
		{name: "smtp needs a host", env: map[string]string{"email_provider": "smtp", "smtp_from": "a@b.c"}, wantErr: "smtp_host is required"},
		{name: "smtp needs a from", env: map[string]string{"email_provider": "smtp", "smtp_host": "h"}, wantErr: "smtp_from is required"},
		{name: "resend needs a key", env: map[string]string{"email_provider": "resend", "resend_from": "a@b.c"}, wantErr: "resend_api_key is required"},
		{name: "resend needs a from", env: map[string]string{"email_provider": "resend", "resend_api_key": "k"}, wantErr: "resend_from is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadWithEnv(t, tt.env)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Load error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// equal compares configs, ignoring which file was read.
func equal(a, b Config) bool {
	a.File, b.File = "", ""
	return reflect.DeepEqual(a, b)
}

// An old deployment still sets cookie_secret; it is ignored, not rejected.
func TestLoadIgnoresLegacyCookieSecret(t *testing.T) {
	if _, err := loadWithEnv(t, map[string]string{"cookie_secret": "short"}); err != nil {
		t.Fatalf("Load: %v, want legacy cookie_secret ignored", err)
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

// emailConfigFromEnv runs Load with the given overrides, and returns the
// validation error.
func emailConfigFromEnv(t *testing.T, overrides map[string]string) error {
	t.Helper()
	_, err := loadWithEnv(t, overrides)
	return err
}

// A digest email is mostly links back to the app, so an enabled provider with
// no hostname sends mail whose every link is relative and therefore dead.
func TestLoad_EmailProviderRequiresHostname(t *testing.T) {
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
			err := emailConfigFromEnv(t, tt.overrides)
			if tt.wantErr && err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}
