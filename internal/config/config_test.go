package config

import (
	"testing"
	"time"
)

func TestLoadFromParsesValues(t *testing.T) {
	values := map[string]string{
		"HTTP_ADDR":                "127.0.0.1:9090",
		"STATIC_ROOT":              "public",
		"UPLOAD_ROOT":              "var/uploads",
		"DB_DSN":                   "user:pass@tcp(localhost:3306)/db",
		"AUTH_SECRET":              "secret",
		"AUTH_TTL":                 "2h",
		"CORS_ALLOWED_ORIGINS":     "https://a.example, https://b.example",
		"DEEPSEEK_API_KEY":         "key",
		"DEEPSEEK_BASE_URL":        "https://deepseek.example/v1",
		"DEEPSEEK_MODEL":           "deepseek-reasoner",
		"DEEPSEEK_TIMEOUT":         "45s",
		"DEEPSEEK_MAX_TOKENS":      "4096",
		"UPLOAD_MAX_BYTES":         "1048576",
		"UPLOAD_TIMEOUT":           "90s",
		"HTTP_READ_HEADER_TIMEOUT": "3s",
	}
	c, err := LoadFrom(func(key string) string { return values[key] })
	if err != nil {
		t.Fatalf("LoadFrom returned error: %v", err)
	}
	if c.HTTPAddr != "127.0.0.1:9090" || c.DBDSN == "" || c.AuthSecret != "secret" {
		t.Fatalf("unexpected basic config: %+v", c)
	}
	if c.AuthTTL != 2*time.Hour || c.DeepSeekTimeout != 45*time.Second || c.UploadTimeout != 90*time.Second {
		t.Fatalf("unexpected durations: %+v", c)
	}
	if c.UploadMaxBytes != 1048576 || c.DeepSeekMaxTokens != 4096 {
		t.Fatalf("unexpected limits: %+v", c)
	}
	if len(c.CORSAllowedOrigins) != 2 || c.CORSAllowedOrigins[0] != "https://a.example" {
		t.Fatalf("unexpected origins: %#v", c.CORSAllowedOrigins)
	}
}

func TestLoadFromDefaults(t *testing.T) {
	c, err := LoadFrom(func(string) string { return "" })
	if err != nil {
		t.Fatalf("LoadFrom returned error: %v", err)
	}
	if c.HTTPAddr != defaultHTTPAddr || c.StaticRoot != defaultStaticRoot || c.UploadRoot != defaultUploadRoot {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.AuthTTL != defaultAuthTTL || c.UploadMaxBytes != defaultUploadMaxBytes {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.AppTimeZone != defaultAppTimeZone {
		t.Fatalf("AppTimeZone = %q, want %q", c.AppTimeZone, defaultAppTimeZone)
	}
}

func TestLoadFromRejectsInvalidValues(t *testing.T) {
	for key, value := range map[string]string{
		"AUTH_TTL":         "never",
		"UPLOAD_TIMEOUT":   "0s",
		"UPLOAD_MAX_BYTES": "-1",
	} {
		_, err := LoadFrom(func(k string) string {
			if k == key {
				return value
			}
			return ""
		})
		if err == nil {
			t.Errorf("LoadFrom(%s=%q) returned nil error", key, value)
		}
	}
}
