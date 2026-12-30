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
	t.Setenv("INGEST_ADDR", "")
	t.Setenv("TZ", "")

	cfg := Load()
	if cfg.ServerAddr != "127.0.0.1:9310" {
		t.Fatalf("expected loopback SERVER_ADDR, got %q", cfg.ServerAddr)
	}
	if cfg.IngestAddr != "" {
		t.Fatalf("expected empty default INGEST_ADDR, got %q", cfg.IngestAddr)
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
	t.Setenv("SERVER_ADDR", "")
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

	t.Run("restricts dev opt-in to loopback addresses", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("ADMIN_TOKEN", "change-me")
		t.Setenv("ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN", "true")
		for _, addr := range []string{"127.0.0.1:9310", "[::1]:9310", "localhost:9310", "LOCALHOST:9310"} {
			t.Setenv("SERVER_ADDR", addr)
			if err := Load().Validate(); err != nil {
				t.Errorf("expected %s to pass, got %v", addr, err)
			}
		}
		for _, addr := range []string{":9310", "0.0.0.0:9310", "[::]:9310", "192.168.1.2:9310", "example.org:9310"} {
			t.Setenv("SERVER_ADDR", addr)
			if err := Load().Validate(); err == nil || !strings.Contains(err.Error(), "loopback") {
				t.Errorf("expected %s to require a custom token, got %v", addr, err)
			}
		}
		t.Setenv("SERVER_ADDR", ":9310")
		t.Setenv("ADMIN_TOKEN", "custom-dev-token")
		if err := Load().Validate(); err != nil {
			t.Fatalf("expected custom dev token to pass, got %v", err)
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
		if cfg.ServerAddr != ":9310" {
			t.Fatalf("unexpected production address %q", cfg.ServerAddr)
		}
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

func TestValidateIngestAddr(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("ADMIN_TOKEN", "strong-secret-token")
	t.Setenv("DATABASE_URL", "postgres://kakeibo:kakeibo@127.0.0.1:5433/kakeibo?sslmode=disable")
	t.Setenv("TZ", "Asia/Shanghai")
	t.Setenv("SERVER_ADDR", ":9310")

	t.Run("accepts distinct valid INGEST_ADDR", func(t *testing.T) {
		t.Setenv("INGEST_ADDR", ":9311")
		cfg := Load()
		if cfg.IngestAddr != ":9311" {
			t.Fatalf("expected :9311, got %q", cfg.IngestAddr)
		}
		if err := cfg.Validate(); err != nil {
			t.Fatalf("expected valid config, got %v", err)
		}
	})

	t.Run("rejects malformed INGEST_ADDR", func(t *testing.T) {
		t.Setenv("INGEST_ADDR", "not-a-host-port")
		if err := Load().Validate(); err == nil || !strings.Contains(err.Error(), "invalid INGEST_ADDR") {
			t.Fatalf("expected invalid INGEST_ADDR error, got %v", err)
		}
	})

	t.Run("rejects INGEST_ADDR equal to SERVER_ADDR", func(t *testing.T) {
		t.Setenv("INGEST_ADDR", ":9310")
		if err := Load().Validate(); err == nil || !strings.Contains(err.Error(), "must differ from SERVER_ADDR") {
			t.Fatalf("expected duplicate address error, got %v", err)
		}
	})

	t.Run("restricts dev default token INGEST_ADDR to loopback", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("ADMIN_TOKEN", "change-me")
		t.Setenv("ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN", "true")
		t.Setenv("SERVER_ADDR", "127.0.0.1:9310")

		t.Setenv("INGEST_ADDR", "127.0.0.1:9311")
		if err := Load().Validate(); err != nil {
			t.Fatalf("expected loopback INGEST_ADDR to pass, got %v", err)
		}

		t.Setenv("INGEST_ADDR", ":9311")
		if err := Load().Validate(); err == nil || !strings.Contains(err.Error(), "loopback INGEST_ADDR") {
			t.Fatalf("expected loopback INGEST_ADDR error, got %v", err)
		}
	})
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
