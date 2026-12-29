package config

import (
	"strings"
	"testing"
)

func TestLoadDefaultsAndValidate(t *testing.T) {
	t.Setenv("APP_ENV", "")
	t.Setenv("ENV", "")
	t.Setenv("ADMIN_TOKEN", "")
	t.Setenv("ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("SERVER_ADDR", "")
	t.Setenv("TZ", "")

	cfg := Load()
	if cfg.ServerAddr != ":9310" {
		t.Fatalf("expected default SERVER_ADDR :9310, got %q", cfg.ServerAddr)
	}
	if cfg.Timezone != DefaultTimezone {
		t.Fatalf("expected default TZ %q, got %q", DefaultTimezone, cfg.Timezone)
	}
	if cfg.Location == nil {
		t.Fatalf("expected non-nil Location for %q", cfg.Timezone)
	}
	if !cfg.AdminTokenIsDefault {
		t.Fatalf("expected AdminTokenIsDefault=true when unset")
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected DATABASE_URL validation error, got %v", err)
	}
}

func TestValidateAdminTokenPolicy(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://kakeibo:kakeibo@127.0.0.1:5433/kakeibo?sslmode=disable")
	t.Setenv("TZ", "Asia/Shanghai")

	t.Run("rejects default token without opt-in", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("ADMIN_TOKEN", "")
		t.Setenv("ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN", "false")

		cfg := Load()
		if err := cfg.Validate(); err == nil {
			t.Fatalf("expected default admin token to be rejected")
		}
	})

	t.Run("allows default token in dev with opt-in", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("ADMIN_TOKEN", "")
		t.Setenv("ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN", "true")

		cfg := Load()
		if err := cfg.Validate(); err != nil {
			t.Fatalf("expected dev opt-in to pass, got %v", err)
		}
	})

	t.Run("forbids default token in production even with opt-in", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("ADMIN_TOKEN", "change-me")
		t.Setenv("ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN", "true")

		cfg := Load()
		if err := cfg.Validate(); err == nil {
			t.Fatalf("expected default token to be rejected in production")
		}
	})

	t.Run("accepts custom secret in production", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("ADMIN_TOKEN", "super-secret-kakeibo-token")
		t.Setenv("ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN", "false")

		cfg := Load()
		if cfg.AdminTokenIsDefault {
			t.Fatalf("expected AdminTokenIsDefault=false")
		}
		if err := cfg.Validate(); err != nil {
			t.Fatalf("expected valid production config, got %v", err)
		}
	})
}

func TestValidateInvalidTimezone(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://kakeibo:kakeibo@127.0.0.1:5433/kakeibo?sslmode=disable")
	t.Setenv("ADMIN_TOKEN", "strong-token")
	t.Setenv("TZ", "Mars/Olympus_Mons")

	cfg := Load()
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "invalid TZ") {
		t.Fatalf("expected invalid TZ error, got %v", err)
	}
}

func TestRedactDatabaseURL(t *testing.T) {
	got := RedactDatabaseURL("postgres://kakeibo:mysecret@127.0.0.1:5433/kakeibo?sslmode=disable")
	if strings.Contains(got, "mysecret") {
		t.Fatalf("password leaked in redacted url: %q", got)
	}
	if !strings.Contains(got, "xxxxx") {
		t.Fatalf("expected redaction mask, got %q", got)
	}

	dsn := RedactDatabaseURL("host=127.0.0.1 user=kakeibo password=secret dbname=kakeibo")
	if strings.Contains(dsn, "secret") || !strings.Contains(dsn, "password=xxxxx") {
		t.Fatalf("unexpected redacted keyword DSN: %q", dsn)
	}
}
