package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/letsssgooo/StudApp/internal/config"
	"github.com/letsssgooo/StudApp/internal/handlers/health"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 15 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 5 * time.Second
)

type App struct {
	server *http.Server
	logger *slog.Logger
}

func New(cfg config.Config, database health.Database, account, administration, schedule http.Handler, logger *slog.Logger) *App {
	application := &App{logger: logger}
	router := chi.NewRouter()
	router.Use(application.recoverPanic)
	router.Get("/health", health.New(database))
	router.Mount("/api/account", account)
	router.Mount("/api/administration", administration)
	router.Mount("/api/schedule", schedule)

	application.server = &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	return application
}

func (a *App) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", a.server.Addr)
	if err != nil {
		return err
	}

	serverErrors := make(chan error, 1)
	go func() {
		err := a.server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		serverErrors <- err
	}()
	a.logger.Info("HTTP server started", "address", listener.Addr().String())

	select {
	case err := <-serverErrors:
		return err
	case <-ctx.Done():
		a.logger.Info("HTTP server stopping")
	}

	shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := a.server.Shutdown(shutdownContext); err != nil {
		// После истечения срока ожидания принудительно закрываем соединения.
		return errors.Join(err, a.server.Close())
	}
	return <-serverErrors
}

func (a *App) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}
				// Значение паники может содержать секреты, поэтому записываем только факт ошибки.
				a.logger.Error("HTTP handler panic", "method", r.Method)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
