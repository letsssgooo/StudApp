package app

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/letsssgooo/StudApp/internal/config"
)

type pingFunc func(context.Context) error

func (f pingFunc) Ping(ctx context.Context) error {
	return f(ctx)
}

func TestRouter(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	application := New(config.Config{}, pingFunc(func(context.Context) error { return nil }), http.NotFoundHandler(), http.NotFoundHandler(), http.NotFoundHandler(), logger)
	tests := []struct {
		method string
		path   string
		status int
	}{
		{method: http.MethodGet, path: "/health", status: http.StatusOK},
		{method: http.MethodPost, path: "/health", status: http.StatusMethodNotAllowed},
		{method: http.MethodGet, path: "/missing", status: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			application.server.Handler.ServeHTTP(response, httptest.NewRequest(tt.method, tt.path, nil))
			if response.Code != tt.status {
				t.Errorf("status = %d, want %d", response.Code, tt.status)
			}
		})
	}
}

func TestPanicDoesNotExposeSecrets(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	database := pingFunc(func(context.Context) error {
		panic("postgres://user:private-password@localhost/studapp")
	})
	application := New(config.Config{}, database, http.NotFoundHandler(), http.NotFoundHandler(), http.NotFoundHandler(), logger)
	response := httptest.NewRecorder()
	application.server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if response.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", response.Code)
	}
	if strings.Contains(response.Body.String()+logs.String(), "private-password") {
		t.Error("panic exposes database credentials")
	}
	if !strings.Contains(logs.String(), "HTTP handler panic") {
		t.Error("panic is missing from the log")
	}
}

func TestRunRejectsOccupiedPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	application := New(config.Config{HTTPAddr: listener.Addr().String()}, nil, http.NotFoundHandler(), http.NotFoundHandler(), http.NotFoundHandler(), logger)
	if err := application.Run(context.Background()); err == nil {
		t.Error("server started on an occupied port")
	}
}

func TestRunStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	application := New(config.Config{HTTPAddr: "127.0.0.1:0"}, nil, http.NotFoundHandler(), http.NotFoundHandler(), http.NotFoundHandler(), logger)
	if err := application.Run(ctx); err != nil {
		t.Fatalf("graceful shutdown failed: %v", err)
	}
}
