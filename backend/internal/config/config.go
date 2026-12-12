package config

import (
	"errors"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const defaultSessionTTL = 24 * time.Hour
const defaultAppOrigin = "http://localhost:5173"

type Config struct {
	AppOrigin   string
	SessionTTL  time.Duration
	HTTPAddr    string
	DatabaseURL string
	LogLevel    slog.Level
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:    strings.TrimSpace(os.Getenv("HTTP_ADDR")),
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}

	host, port, err := net.SplitHostPort(cfg.HTTPAddr)
	if err != nil || strings.ContainsAny(host, "/@?# \t\r\n") {
		return Config{}, errors.New("HTTP_ADDR must be a host:port address")
	}
	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		return Config{}, errors.New("HTTP_ADDR must contain a port between 1 and 65535")
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	databaseURL, err := url.Parse(cfg.DatabaseURL)
	if err != nil {
		return Config{}, errors.New("DATABASE_URL must be a valid PostgreSQL URL")
	}
	if databaseURL.Scheme != "postgres" && databaseURL.Scheme != "postgresql" {
		return Config{}, errors.New("DATABASE_URL must use the postgres or postgresql scheme")
	}
	if databaseURL.Hostname() == "" || databaseURL.Path == "" || databaseURL.Path == "/" {
		return Config{}, errors.New("DATABASE_URL must include a host and database name")
	}
	if databaseURL.Fragment != "" {
		return Config{}, errors.New("DATABASE_URL must not contain a fragment")
	}
	if _, err := url.ParseQuery(databaseURL.RawQuery); err != nil {
		return Config{}, errors.New("DATABASE_URL must contain valid query parameters")
	}
	if databasePort := databaseURL.Port(); databasePort != "" {
		portNumber, err := strconv.ParseUint(databasePort, 10, 16)
		if err != nil || portNumber == 0 {
			return Config{}, errors.New("DATABASE_URL must contain a port between 1 and 65535")
		}
	}

	logLevel := strings.TrimSpace(os.Getenv("LOG_LEVEL"))
	if logLevel == "" {
		logLevel = "INFO"
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(logLevel)); err != nil {
		return Config{}, errors.New("LOG_LEVEL must be a slog level such as DEBUG, INFO, WARN or ERROR")
	}

	cfg.AppOrigin = strings.TrimSpace(os.Getenv("APP_ORIGIN"))
	if cfg.AppOrigin == "" {
		cfg.AppOrigin = defaultAppOrigin
	}
	origin, err := url.Parse(cfg.AppOrigin)
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") || origin.Hostname() == "" || origin.User != nil || origin.String() != origin.Scheme+"://"+origin.Host {
		return Config{}, errors.New("APP_ORIGIN must be an HTTP(S) origin without a path")
	}
	cfg.SessionTTL = defaultSessionTTL
	if raw := os.Getenv("SESSION_TTL"); raw != "" {
		cfg.SessionTTL, err = time.ParseDuration(raw)
		if err != nil || cfg.SessionTTL < time.Second {
			return Config{}, errors.New("SESSION_TTL must be a duration of at least 1s")
		}
	}
	return cfg, nil
}

func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("http_addr", c.HTTPAddr),
		slog.String("database_url", "[REDACTED]"),
		slog.String("log_level", c.LogLevel.String()),
	)
}
