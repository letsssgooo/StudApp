package config

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	const databaseURL = "postgres://studapp:secret@localhost:5432/studapp?sslmode=disable"
	tests := []struct {
		name     string
		httpAddr string
		database string
		logLevel string
		wantAddr string
		wantLog  slog.Level
		wantErr  string
	}{
		{name: "defaults", database: databaseURL, wantAddr: ":8080", wantLog: slog.LevelInfo},
		{name: "explicit values", httpAddr: "127.0.0.1:9000", database: databaseURL, logLevel: "debug", wantAddr: "127.0.0.1:9000", wantLog: slog.LevelDebug},
		{name: "IPv6", httpAddr: "[::1]:8080", database: databaseURL, logLevel: "WARN", wantAddr: "[::1]:8080", wantLog: slog.LevelWarn},
		{name: "postgresql scheme", database: "postgresql://localhost/studapp", wantAddr: ":8080", wantLog: slog.LevelInfo},
		{name: "surrounding whitespace", httpAddr: " :8080 ", database: " " + databaseURL + " ", logLevel: " ERROR ", wantAddr: ":8080", wantLog: slog.LevelError},
		{name: "missing database", wantErr: "DATABASE_URL is required"},
		{name: "blank database", database: " \t ", wantErr: "DATABASE_URL is required"},
		{name: "missing HTTP port", httpAddr: "localhost", database: databaseURL, wantErr: "HTTP_ADDR"},
		{name: "empty HTTP port", httpAddr: "localhost:", database: databaseURL, wantErr: "HTTP_ADDR"},
		{name: "named HTTP port", httpAddr: "localhost:http", database: databaseURL, wantErr: "HTTP_ADDR"},
		{name: "zero HTTP port", httpAddr: ":0", database: databaseURL, wantErr: "HTTP_ADDR"},
		{name: "large HTTP port", httpAddr: ":65536", database: databaseURL, wantErr: "HTTP_ADDR"},
		{name: "negative HTTP port", httpAddr: ":-1", database: databaseURL, wantErr: "HTTP_ADDR"},
		{name: "HTTP host with path", httpAddr: "localhost/path:8080", database: databaseURL, wantErr: "HTTP_ADDR"},
		{name: "HTTP host with credentials", httpAddr: "user@localhost:8080", database: databaseURL, wantErr: "HTTP_ADDR"},
		{name: "HTTP host with whitespace", httpAddr: "local host:8080", database: databaseURL, wantErr: "HTTP_ADDR"},
		{name: "minimum HTTP port", httpAddr: ":1", database: databaseURL, wantAddr: ":1", wantLog: slog.LevelInfo},
		{name: "maximum HTTP port", httpAddr: ":65535", database: databaseURL, wantAddr: ":65535", wantLog: slog.LevelInfo},
		{name: "wrong database scheme", database: "https://localhost/studapp", wantErr: "DATABASE_URL"},
		{name: "malformed database URL", database: "postgres://studapp:secret%invalid@localhost/studapp", wantErr: "DATABASE_URL"},
		{name: "missing database host", database: "postgres:///studapp", wantErr: "DATABASE_URL"},
		{name: "missing database name", database: "postgres://localhost/", wantErr: "DATABASE_URL"},
		{name: "invalid database port", database: "postgres://localhost:invalid/studapp", wantErr: "DATABASE_URL"},
		{name: "zero database port", database: "postgres://localhost:0/studapp", wantErr: "DATABASE_URL"},
		{name: "large database port", database: "postgres://localhost:65536/studapp", wantErr: "DATABASE_URL"},
		{name: "database fragment", database: "postgres://localhost/studapp#fragment", wantErr: "DATABASE_URL"},
		{name: "malformed database query", database: "postgres://localhost/studapp?password=%invalid", wantErr: "DATABASE_URL"},
		{name: "invalid log level", database: databaseURL, logLevel: "verbose", wantErr: "LOG_LEVEL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HTTP_ADDR", tt.httpAddr)
			t.Setenv("DATABASE_URL", tt.database)
			t.Setenv("LOG_LEVEL", tt.logLevel)

			cfg, err := Load()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load() error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() failed: %v", err)
			}
			if cfg.HTTPAddr != tt.wantAddr || cfg.LogLevel != tt.wantLog {
				t.Errorf("address/level = %q/%s, want %q/%s", cfg.HTTPAddr, cfg.LogLevel, tt.wantAddr, tt.wantLog)
			}
			if cfg.DatabaseURL != strings.TrimSpace(tt.database) {
				t.Error("database URL differs from the configured value")
			}
		})
	}
}

func TestLoadErrorsDoNotExposeInput(t *testing.T) {
	const secret = "private-credential"
	tests := []struct {
		name     string
		httpAddr string
		database string
		logLevel string
	}{
		{name: "HTTP address", httpAddr: secret, database: "postgres://localhost/studapp"},
		{name: "URL parse error", database: "postgres://user:" + secret + "%invalid@localhost/studapp"},
		{name: "URL validation error", database: "https://user:" + secret + "@localhost/studapp"},
		{name: "log level", database: "postgres://localhost/studapp", logLevel: secret},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HTTP_ADDR", tt.httpAddr)
			t.Setenv("DATABASE_URL", tt.database)
			t.Setenv("LOG_LEVEL", tt.logLevel)
			_, err := Load()
			if err == nil {
				t.Fatal("Load() succeeded with invalid settings")
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatal("configuration error exposes input")
			}
		})
	}
}

func TestConfigLoggingRedactsDatabaseURL(t *testing.T) {
	const databaseURL = "postgres://user:private-password@localhost/studapp?password=query-secret"
	cfg := Config{HTTPAddr: ":8080", DatabaseURL: databaseURL, LogLevel: slog.LevelInfo}
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	logger.Info("configuration loaded", "config", cfg)
	logger.Info("configuration pointer", "config", &cfg)

	for _, secret := range []string{databaseURL, "private-password", "query-secret"} {
		if strings.Contains(output.String(), secret) {
			t.Fatal("log exposes database credentials")
		}
	}
	if !strings.Contains(output.String(), "[REDACTED]") {
		t.Fatal("log is missing the redacted database field")
	}
}

func TestAccountSettings(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/studapp")
	t.Setenv("APP_ORIGIN", "https://studapp.example.org")
	t.Setenv("SESSION_TTL", "30m")
	cfg, err := Load()
	if err != nil || cfg.AppOrigin != "https://studapp.example.org" || cfg.SessionTTL != 30*time.Minute {
		t.Fatalf("unexpected session settings: %v", err)
	}
	for key, value := range map[string]string{"APP_ORIGIN": "https://example.org/path", "SESSION_TTL": "-1h"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, value)
			if _, err := Load(); err == nil {
				t.Fatal("invalid value accepted")
			}
		})
	}
}
