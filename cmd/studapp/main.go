package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/letsssgooo/StudApp/internal/app"
	"github.com/letsssgooo/StudApp/internal/config"
	"github.com/letsssgooo/StudApp/internal/infrastructure/postgres"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
		logger.Error("configuration failed", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))
	logger.Info("application initialized", "config", cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	database, err := postgres.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database initialization failed", "error", err)
		stop()
		os.Exit(1)
	}

	application := app.New(cfg, database, logger)
	err = application.Run(ctx)
	database.Close()
	stop()
	logger.Info("application stopped")
	if err != nil {
		logger.Error("HTTP server failed", "error", err)
		os.Exit(1)
	}
}
