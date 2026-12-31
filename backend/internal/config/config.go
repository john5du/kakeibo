package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultAdminToken is used when ADMIN_TOKEN is unset. Forbidden in production
// unless explicitly opted into via ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN in dev.
const DefaultAdminToken = "change-me"

// DefaultTimezone is the default ledger timezone used for monthly/yearly
// boundary aggregation and shortcut timestamps.
const DefaultTimezone = "Asia/Shanghai"

type Config struct {
	ServerAddr            string
	IngestAddr            string
	UIDist                string
	DatabaseURL           string
	CORSAllowedOrigins    []string
	TrustForwardedHeaders bool
	AdminToken            string
	AdminTokenIsDefault   bool
	Timezone              string
	Location              *time.Location
	timezoneErr           error
}

// ConfigError represents an actionable configuration error.
type ConfigError struct {
	Message string
}

func (e *ConfigError) Error() string {
	if e == nil {
		return "config error"
	}
	return e.Message
}

var (
	errDatabaseURLRequired = &ConfigError{
		Message: "DATABASE_URL is required (PostgreSQL 19)",
	}
	errDefaultAdminTokenInProduction = &ConfigError{
		Message: `ADMIN_TOKEN must be set to a strong secret in production (default "change-me" is not allowed)`,
	}
	errDefaultAdminTokenRejected = &ConfigError{
		Message: `ADMIN_TOKEN is the insecure default "change-me"; set ADMIN_TOKEN to a strong secret, or set ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN=true for local development only`,
	}
)

// IsProduction reports whether APP_ENV or ENV is production/prod.
func IsProduction() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if env == "" {
		env = strings.ToLower(strings.TrimSpace(os.Getenv("ENV")))
	}
	return env == "production" || env == "prod"
}

// Environment returns the canonical runtime environment name.
func Environment() string {
	if IsProduction() {
		return "production"
	}
	return "development"
}

// AllowInsecureDefaultAdminToken reports whether the insecure default token is
// explicitly allowed for local development.
func AllowInsecureDefaultAdminToken() bool {
	return parseBool(os.Getenv("ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN"))
}

func Load() Config {
	adminToken := strings.TrimSpace(os.Getenv("ADMIN_TOKEN"))
	adminTokenIsDefault := false
	if adminToken == "" || adminToken == DefaultAdminToken {
		adminToken = DefaultAdminToken
		adminTokenIsDefault = true
	}

	tzName := strings.TrimSpace(os.Getenv("TZ"))
	if tzName == "" {
		tzName = DefaultTimezone
	}
	loc, tzErr := time.LoadLocation(tzName)

	defaultAddr := "127.0.0.1:9310"
	if IsProduction() {
		defaultAddr = ":9310"
	}
	cfg := Config{
		ServerAddr:            getEnv("SERVER_ADDR", defaultAddr),
		IngestAddr:            strings.TrimSpace(os.Getenv("INGEST_ADDR")),
		UIDist:                getEnv("UI_DIST", "./frontend/out"),
		DatabaseURL:           strings.TrimSpace(os.Getenv("DATABASE_URL")),
		CORSAllowedOrigins:    splitOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")),
		TrustForwardedHeaders: parseBool(os.Getenv("TRUST_FORWARDED_HEADERS")),
		AdminToken:            adminToken,
		AdminTokenIsDefault:   adminTokenIsDefault,
		Timezone:              tzName,
		Location:              loc,
		timezoneErr:           tzErr,
	}

	if abs, err := filepath.Abs(cfg.UIDist); err == nil {
		cfg.UIDist = abs
	}

	return cfg
}

// Validate checks that required configuration is present and safe for the
// current runtime environment.
func (c Config) Validate() error {
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return errDatabaseURLRequired
	}
	if c.timezoneErr != nil {
		return &ConfigError{
			Message: fmt.Sprintf("invalid TZ %q: %v", c.Timezone, c.timezoneErr),
		}
	}
	if c.Location == nil {
		if _, err := time.LoadLocation(c.Timezone); err != nil {
			return &ConfigError{
				Message: fmt.Sprintf("invalid TZ %q: %v", c.Timezone, err),
			}
		}
	}
	if c.IngestAddr != "" {
		if _, _, err := net.SplitHostPort(c.IngestAddr); err != nil {
			return &ConfigError{
				Message: fmt.Sprintf("invalid INGEST_ADDR %q: %v", c.IngestAddr, err),
			}
		}
		if c.IngestAddr == c.ServerAddr {
			return &ConfigError{
				Message: fmt.Sprintf("INGEST_ADDR %q must differ from SERVER_ADDR %q", c.IngestAddr, c.ServerAddr),
			}
		}
	}
	if c.AdminTokenIsDefault {
		if IsProduction() {
			return errDefaultAdminTokenInProduction
		}
		if !AllowInsecureDefaultAdminToken() {
			return errDefaultAdminTokenRejected
		}
		host, _, err := net.SplitHostPort(c.ServerAddr)
		if err != nil || !isLoopbackHost(host) {
			return &ConfigError{
				Message: "default ADMIN_TOKEN requires a loopback SERVER_ADDR (e.g. 127.0.0.1:9310). Set a strong ADMIN_TOKEN to listen on other interfaces",
			}
		}
		if c.IngestAddr != "" {
			ingestHost, _, err := net.SplitHostPort(c.IngestAddr)
			if err != nil || !isLoopbackHost(ingestHost) {
				return &ConfigError{
					Message: "default ADMIN_TOKEN requires a loopback INGEST_ADDR (e.g. 127.0.0.1:9311). Set a strong ADMIN_TOKEN to listen on other interfaces",
				}
			}
		}
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// EffectiveLocation returns the configured timezone location or UTC as fallback.
func (c Config) EffectiveLocation() *time.Location {
	if c.Location != nil {
		return c.Location
	}
	if tz := strings.TrimSpace(c.Timezone); tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation(DefaultTimezone); err == nil {
		return loc
	}
	return time.UTC
}

func getEnv(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func splitOrigins(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func parseBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// RedactDatabaseURL strips any password from a PostgreSQL URI or DSN string.
func RedactDatabaseURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	parsed, err := url.Parse(trimmed)
	if err == nil && parsed.Scheme != "" {
		if parsed.User != nil {
			username := parsed.User.Username()
			if _, hasPassword := parsed.User.Password(); hasPassword {
				parsed.User = url.UserPassword(username, "xxxxx")
			} else {
				parsed.User = url.User(username)
			}
		}
		return parsed.String()
	}

	parts := strings.Fields(trimmed)
	for i, part := range parts {
		if strings.HasPrefix(strings.ToLower(part), "password=") {
			parts[i] = "password=xxxxx"
		}
	}
	return strings.Join(parts, " ")
}
