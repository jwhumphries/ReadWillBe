// Package config loads the app configuration once, from READWILLBE_*
// environment variables, flags and an optional yaml file, into a validated
// Config. It is the only package that reads viper or the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/spf13/afero"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// EnvPrefix is the prefix of every environment variable the app reads.
const EnvPrefix = "READWILLBE"

// Config holds the runtime configuration for the readwillbe server.
type Config struct {
	// File is the config file that was read, or empty when none was.
	File string `mapstructure:"-"`

	Port            string `mapstructure:"port"`
	LogLevel        string `mapstructure:"log_level"`
	DBPath          string `mapstructure:"db_path"`
	AllowSignup     bool   `mapstructure:"allow_signup"`
	SeedDB          bool   `mapstructure:"seed_db"`
	TZ              string `mapstructure:"tz"`
	VAPIDPublicKey  string `mapstructure:"vapid_public_key"`
	VAPIDPrivateKey string `mapstructure:"vapid_private_key"`
	// Hostname is the server's public origin, as a full base URL
	// ("https://read.example.com") or a bare host assumed to be https.
	// Read it through [Config.BaseURL], never directly.
	Hostname string `mapstructure:"hostname"`
	// SecureCookies marks the session and CSRF cookies Secure. Set it
	// wherever the app is reached over https, including behind a TLS ingress.
	SecureCookies bool `mapstructure:"secure_cookies"`
	// DevReloadURL is pinged by dev builds once the server listens, so Vite
	// reloads the browser. Ignored by release builds.
	DevReloadURL string `mapstructure:"dev_reload_url"`

	// Email configuration (mutually exclusive: set EITHER SMTP OR Resend)
	EmailProvider string `mapstructure:"email_provider"` // "smtp" or "resend" (empty = disabled)

	// SMTP settings (used when EmailProvider = "smtp")
	SMTPHost     string `mapstructure:"smtp_host"`
	SMTPPort     int    `mapstructure:"smtp_port"`
	SMTPUsername string `mapstructure:"smtp_username"`
	SMTPPassword string `mapstructure:"smtp_password"`
	SMTPFrom     string `mapstructure:"smtp_from"` // "ReadWillBe <noreply@example.com>"
	SMTPTLS      string `mapstructure:"smtp_tls"`  // "none", "starttls", "tls" (default: "starttls")

	// Resend settings (used when EmailProvider = "resend")
	ResendAPIKey string `mapstructure:"resend_api_key"`
	ResendFrom   string `mapstructure:"resend_from"` // "ReadWillBe <noreply@example.com>"
}

// flagKeys maps config keys to the persistent flags that override them.
func flagKeys() map[string]string {
	return map[string]string{"port": "port", "log_level": "log-level"}
}

// Load reads the configuration (see [Read]) and validates it.
func Load(fsys afero.Fs, file string, flags *pflag.FlagSet) (Config, error) {
	cfg, err := Read(fsys, file, flags)
	if err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Read reads the defaults, then readwillbe.yaml in the working directory or
// the file given, both from fsys, then the environment, then any flags that were set, without
// validating the result. A missing default file is fine; a missing file that
// was asked for is an error. flags may be nil.
func Read(fsys afero.Fs, file string, flags *pflag.FlagSet) (Config, error) {
	v := viper.New()
	v.SetFs(fsys)
	v.SetDefault("port", "8080")
	v.SetDefault("log_level", "info")
	v.SetDefault("db_path", "./tmp/readwillbe.db")
	v.SetDefault("allow_signup", true)
	v.SetDefault("seed_db", false)
	v.SetDefault("tz", "")
	v.SetDefault("vapid_public_key", "")
	v.SetDefault("vapid_private_key", "")
	v.SetDefault("hostname", "")
	v.SetDefault("secure_cookies", false)
	v.SetDefault("dev_reload_url", "")
	v.SetDefault("email_provider", "")
	v.SetDefault("smtp_host", "")
	v.SetDefault("smtp_port", 587)
	v.SetDefault("smtp_username", "")
	v.SetDefault("smtp_password", "")
	v.SetDefault("smtp_from", "")
	v.SetDefault("smtp_tls", "starttls")
	v.SetDefault("resend_api_key", "")
	v.SetDefault("resend_from", "")
	v.SetEnvPrefix(EnvPrefix)
	v.AutomaticEnv()
	if flags != nil {
		for key, name := range flagKeys() {
			if f := flags.Lookup(name); f != nil {
				if err := v.BindPFlag(key, f); err != nil {
					return Config{}, fmt.Errorf("bind flag %s: %w", name, err)
				}
			}
		}
	}

	if file != "" {
		v.SetConfigFile(file)
	} else {
		v.SetConfigName("readwillbe")
		v.SetConfigType("yaml")
		v.AddConfigPath(".")
	}
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if file != "" || !errors.As(err, &notFound) {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	cfg.File = v.ConfigFileUsed()
	if cfg.Port != "" && cfg.Port[0] != ':' {
		cfg.Port = ":" + cfg.Port
	}
	cfg.EmailProvider = strings.ToLower(cfg.EmailProvider)
	cfg.SMTPTLS = strings.ToLower(cfg.SMTPTLS)
	if cfg.SMTPTLS == "" {
		cfg.SMTPTLS = "starttls"
	}
	return cfg, nil
}

// Validate reports the first invalid setting.
func (c Config) Validate() error {
	var level slog.Level
	if err := level.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return fmt.Errorf("log_level %q: want debug, info, warn or error", c.LogLevel)
	}

	switch c.EmailProvider {
	case "":
	case "smtp":
		if c.SMTPHost == "" {
			return errors.New("smtp_host is required when email_provider is 'smtp'")
		}
		if c.SMTPFrom == "" {
			return errors.New("smtp_from is required when email_provider is 'smtp'")
		}
	case "resend":
		if c.ResendAPIKey == "" {
			return errors.New("resend_api_key is required when email_provider is 'resend'")
		}
		if c.ResendFrom == "" {
			return errors.New("resend_from is required when email_provider is 'resend'")
		}
	default:
		return errors.New("email_provider must be 'smtp', 'resend', or empty")
	}

	// A digest is mostly links back to the app, so an enabled provider with no
	// hostname would send mail whose every link is relative and therefore dead.
	// Push degrades the same way but still delivers, so it only warns.
	if c.EmailProvider != "" && strings.TrimSpace(c.Hostname) == "" {
		return errors.New("hostname is required when email_provider is set, because digest emails link back to the app (set READWILLBE_HOSTNAME, e.g. https://read.example.com)")
	}
	return nil
}

// Level is LogLevel parsed; call Validate first.
func (c Config) Level() slog.Level {
	var level slog.Level
	_ = level.UnmarshalText([]byte(c.LogLevel))
	return level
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
