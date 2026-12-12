package main

import (
	"context"
	scheduleHTTP "github.com/letsssgooo/StudApp/internal/handlers/schedule"
	scheduleRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/schedule"
	"github.com/letsssgooo/StudApp/internal/services/schedule"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/letsssgooo/StudApp/internal/app"
	"github.com/letsssgooo/StudApp/internal/config"
	accountHTTP "github.com/letsssgooo/StudApp/internal/handlers/account"
	adminHTTP "github.com/letsssgooo/StudApp/internal/handlers/administration"
	"github.com/letsssgooo/StudApp/internal/infrastructure/postgres"
	accountRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
	adminRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/administration"
	"github.com/letsssgooo/StudApp/internal/services/account"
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

	administration := adminRepo.New(database)
	accounts := account.New(accountRepo.New(database), administration, cfg.SessionTTL)
	accountHandler := accountHTTP.New(accounts, cfg.SessionTTL, strings.HasPrefix(cfg.AppOrigin, "https://"), cfg.AppOrigin)
	adminHandler := adminHTTP.New(accounts, administration, cfg.AppOrigin)
	scheduleHandler := scheduleHTTP.New(accounts, schedule.New(scheduleRepo.New(database), nil, nil), cfg.AppOrigin)
	application := app.New(cfg, database, accountHandler.Routes(), adminHandler.Routes(), scheduleHandler.Routes(), logger)
	err = application.Run(ctx)
	database.Close()
	stop()
	logger.Info("application stopped")
	if err != nil {
		logger.Error("HTTP server failed", "error", err)
		os.Exit(1)
	}
}
