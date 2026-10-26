// Package config contains the process configuration for the Go service.
//
// Configuration is deliberately kept in a small, dependency-free package so
// that feature packages can consume the same values without importing the
// server or command packages.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultHTTPAddr       = ":8080"
	defaultStaticRoot     = "."
	defaultUploadRoot     = "./uploads"
	defaultAuthTTL        = 24 * time.Hour
	defaultDeepSeekURL    = "https://api.deepseek.com"
	defaultDeepSeekModel  = "deepseek-chat"
	defaultDeepSeekTO     = 60 * time.Second
	defaultUploadMaxBytes = 50 * 1024 * 1024
	defaultUploadTimeout  = 5 * time.Minute
	defaultAppTimeZone    = "Asia/Shanghai"
)

// Config is the complete runtime configuration for the service.
//
// Durations use Go's duration syntax (for example, "30s" or "24h").
// UploadMaxBytes is an inclusive limit on a request body in bytes.
type Config struct {
	HTTPAddr   string
	StaticRoot string
	UploadRoot string
	DBDSN      string

	AuthSecret string
	AuthTTL    time.Duration

	// AppTimeZone is the wall-clock zone used for DATETIME values in MySQL and
	// for parsing/formatting times in API responses. The legacy PHP data is
	// stored in Asia/Shanghai wall-clock time, so that is the default.
	AppTimeZone string

	CORSAllowedOrigins []string

	DeepSeekAPIKey    string
	DeepSeekBaseURL   string
	DeepSeekModel     string
	DeepSeekTimeout   time.Duration
	DeepSeekMaxTokens int

	UploadMaxBytes int64
	UploadTimeout  time.Duration

	// HTTP server timeouts are included here so command/server and tests use
	// one source of truth. They are not required by feature registrars.
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
}

// Load reads configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom is the testable form of Load. The getter should return an empty
// string for an unset key. Empty values therefore behave like omitted values
// for settings that have a safe default, while secrets and DSNs remain empty.
func LoadFrom(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}

	c := Config{
		HTTPAddr:          valueOr(getenv("HTTP_ADDR"), defaultHTTPAddr),
		StaticRoot:        valueOr(getenv("STATIC_ROOT"), defaultStaticRoot),
		UploadRoot:        valueOr(getenv("UPLOAD_ROOT"), defaultUploadRoot),
		DBDSN:             strings.TrimSpace(getenv("DB_DSN")),
		AuthSecret:        getenv("AUTH_SECRET"),
		AuthTTL:           defaultAuthTTL,
		AppTimeZone:       valueOr(getenv("APP_TIME_ZONE"), defaultAppTimeZone),
		DeepSeekAPIKey:    getenv("DEEPSEEK_API_KEY"),
		DeepSeekBaseURL:   valueOr(getenv("DEEPSEEK_BASE_URL"), defaultDeepSeekURL),
		DeepSeekModel:     valueOr(getenv("DEEPSEEK_MODEL"), defaultDeepSeekModel),
		DeepSeekTimeout:   defaultDeepSeekTO,
		DeepSeekMaxTokens: 0,
		UploadMaxBytes:    defaultUploadMaxBytes,
		UploadTimeout:     defaultUploadTimeout,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		ShutdownTimeout:   10 * time.Second,
	}

	var err error
	if c.AuthTTL, err = durationValue(getenv, "AUTH_TTL", defaultAuthTTL); err != nil {
		return Config{}, err
	}
	if c.DeepSeekTimeout, err = durationValue(getenv, "DEEPSEEK_TIMEOUT", defaultDeepSeekTO); err != nil {
		return Config{}, err
	}
	if c.UploadTimeout, err = durationValue(getenv, "UPLOAD_TIMEOUT", defaultUploadTimeout); err != nil {
		return Config{}, err
	}
	if c.ReadHeaderTimeout, err = durationValue(getenv, "HTTP_READ_HEADER_TIMEOUT", c.ReadHeaderTimeout); err != nil {
		return Config{}, err
	}
	if c.ReadTimeout, err = durationValue(getenv, "HTTP_READ_TIMEOUT", c.ReadTimeout); err != nil {
		return Config{}, err
	}
	if c.WriteTimeout, err = durationValue(getenv, "HTTP_WRITE_TIMEOUT", c.WriteTimeout); err != nil {
		return Config{}, err
	}
	if c.IdleTimeout, err = durationValue(getenv, "HTTP_IDLE_TIMEOUT", c.IdleTimeout); err != nil {
		return Config{}, err
	}
	if c.ShutdownTimeout, err = durationValue(getenv, "SHUTDOWN_TIMEOUT", c.ShutdownTimeout); err != nil {
		return Config{}, err
	}
	if c.UploadMaxBytes, err = int64Value(getenv, "UPLOAD_MAX_BYTES", defaultUploadMaxBytes); err != nil {
		return Config{}, err
	}
	if c.DeepSeekMaxTokens, err = intValue(getenv, "DEEPSEEK_MAX_TOKENS", 0); err != nil {
		return Config{}, err
	}

	c.CORSAllowedOrigins = csvValue(getenv("CORS_ALLOWED_ORIGINS"))
	return c, nil
}

// FromEnv is kept as a descriptive alias for callers that prefer that name.
func FromEnv(getenv func(string) string) (Config, error) {
	return LoadFrom(getenv)
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func durationValue(getenv func(string) string, key string, fallback time.Duration) (time.Duration, error) {
	value := strings.TrimSpace(getenv(key))
	if value == "" {
		return fallback, nil
	}
	// Accept a plain integer as seconds as a convenience for container
	// environments, while retaining the less ambiguous Go duration format.
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		if seconds <= 0 {
			return 0, fmt.Errorf("%s must be greater than zero", key)
		}
		return time.Duration(seconds) * time.Second, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		if err == nil {
			err = fmt.Errorf("must be greater than zero")
		}
		return 0, fmt.Errorf("invalid %s %q: %w", key, value, err)
	}
	return d, nil
}

func int64Value(getenv func(string) string, key string, fallback int64) (int64, error) {
	value := strings.TrimSpace(getenv(key))
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 {
		if err == nil {
			err = fmt.Errorf("must be greater than zero")
		}
		return 0, fmt.Errorf("invalid %s %q: %w", key, value, err)
	}
	return n, nil
}

func intValue(getenv func(string) string, key string, fallback int) (int, error) {
	value := strings.TrimSpace(getenv(key))
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		if err == nil {
			err = fmt.Errorf("must not be negative")
		}
		return 0, fmt.Errorf("invalid %s %q: %w", key, value, err)
	}
	return n, nil
}

func csvValue(value string) []string {
	parts := strings.Split(value, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		if origin := strings.TrimSpace(part); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}
