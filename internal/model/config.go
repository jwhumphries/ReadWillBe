// Package model defines the core domain types and configuration used by
// the readwillbe server.
package model

import (
	"os"
	"strings"

	"github.com/pkg/errors"
	"github.com/spf13/viper"
)

// Config holds the runtime configuration for the readwillbe server.
type Config struct {
	DBPath          string
	AllowSignup     bool
	SeedDB          bool
	Port            string
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	// Hostname is the server's public origin, as a full base URL
	// ("https://read.example.com") or a bare host assumed to be https.
	// Read it through [Config.BaseURL], never directly.
	Hostname string

	// Email configuration (mutually exclusive: set EITHER SMTP OR Resend)
	EmailProvider string // "smtp" or "resend" (empty = disabled)

	// SMTP settings (used when EmailProvider = "smtp")
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string // "ReadWillBe <noreply@example.com>"
	SMTPTLS      string // "none", "starttls", "tls" (default: "starttls")

	// Resend settings (used when EmailProvider = "resend")
	ResendAPIKey string
	ResendFrom   string // "ReadWillBe <noreply@example.com>"
}

// IsProduction reports whether the server is running with GO_ENV set to
// production or prod.
func (c Config) IsProduction() bool {
	env := strings.ToLower(os.Getenv("GO_ENV"))
	return env == "production" || env == "prod"
}

// BaseURL returns the public origin of the server, without a trailing slash,
// for building absolute links in email and push payloads.
//
// Hostname is accepted either as a full base URL ("https://read.example.com")
// or as a bare host ("read.example.com"), which is assumed to be served over
// https. Returning a complete origin keeps callers from concatenating a scheme
// of their own onto a value that may already carry one.
//
// Returns an empty string when no hostname is configured; callers that need an
// absolute link should check for that.
func (c Config) BaseURL() string {
	host := strings.TrimSpace(c.Hostname)
	if host == "" {
		return ""
	}

	lower := strings.ToLower(host)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		host = "https://" + host
	}

	return strings.TrimRight(host, "/")
}

// EmailEnabled reports whether an email provider (smtp or resend) is configured.
func (c Config) EmailEnabled() bool {
	return c.EmailProvider == "smtp" || c.EmailProvider == "resend"
}

// ConfigFromViper builds a [Config] from the currently configured viper
// values, validating required fields.
func ConfigFromViper() (Config, error) {
	port := viper.GetString("port")
	if port != "" && port[0] != ':' {
		port = ":" + port
	}

	// Validate email provider config
	emailProvider := strings.ToLower(viper.GetString("email_provider"))
	if emailProvider != "" && emailProvider != "smtp" && emailProvider != "resend" {
		return Config{}, errors.New("email_provider must be 'smtp', 'resend', or empty")
	}

	if emailProvider == "smtp" {
		if viper.GetString("smtp_host") == "" {
			return Config{}, errors.New("smtp_host is required when email_provider is 'smtp'")
		}
		if viper.GetString("smtp_from") == "" {
			return Config{}, errors.New("smtp_from is required when email_provider is 'smtp'")
		}
	}

	if emailProvider == "resend" {
		if viper.GetString("resend_api_key") == "" {
			return Config{}, errors.New("resend_api_key is required when email_provider is 'resend'")
		}
		if viper.GetString("resend_from") == "" {
			return Config{}, errors.New("resend_from is required when email_provider is 'resend'")
		}
	}

	// A digest is mostly links back to the app, so an enabled provider with no
	// hostname would send mail whose every link is relative and therefore dead.
	// Push degrades the same way but still delivers, so it only warns.
	if emailProvider != "" && strings.TrimSpace(viper.GetString("hostname")) == "" {
		return Config{}, errors.New("hostname is required when email_provider is set, because digest emails link back to the app (set READWILLBE_HOSTNAME, e.g. https://read.example.com)")
	}

	smtpTLS := strings.ToLower(viper.GetString("smtp_tls"))
	if smtpTLS == "" {
		smtpTLS = "starttls"
	}

	return Config{
		DBPath:          viper.GetString("db_path"),
		AllowSignup:     viper.GetBool("allow_signup"),
		SeedDB:          viper.GetBool("seed_db"),
		Port:            port,
		VAPIDPublicKey:  viper.GetString("vapid_public_key"),
		VAPIDPrivateKey: viper.GetString("vapid_private_key"),
		Hostname:        viper.GetString("hostname"),
		EmailProvider:   emailProvider,
		SMTPHost:        viper.GetString("smtp_host"),
		SMTPPort:        viper.GetInt("smtp_port"),
		SMTPUsername:    viper.GetString("smtp_username"),
		SMTPPassword:    viper.GetString("smtp_password"),
		SMTPFrom:        viper.GetString("smtp_from"),
		SMTPTLS:         smtpTLS,
		ResendAPIKey:    viper.GetString("resend_api_key"),
		ResendFrom:      viper.GetString("resend_from"),
	}, nil
}
