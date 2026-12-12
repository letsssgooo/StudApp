package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	expectedHealthCheckTimeout = 2 * time.Second
	maxHealthTestDuration      = 3 * time.Second
)

type pingFunc func(context.Context) error

func (f pingFunc) Ping(ctx context.Context) error {
	return f(ctx)
}

func TestHealth(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantCode   int
		wantStatus string
	}{
		{name: "available", wantCode: http.StatusOK, wantStatus: "ok"},
		{
			name:       "unavailable",
			err:        errors.New("postgres://user:private-password@localhost/studapp"),
			wantCode:   http.StatusServiceUnavailable,
			wantStatus: "unavailable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := New(pingFunc(func(ctx context.Context) error {
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) > expectedHealthCheckTimeout {
					t.Error("database check has no bounded deadline")
				}
				return tt.err
			}))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
			if response.Code != tt.wantCode {
				t.Errorf("status = %d, want %d", response.Code, tt.wantCode)
			}
			if response.Header().Get("Content-Type") != "application/json" {
				t.Error("response must be JSON")
			}
			var body struct {
				Status string `json:"status"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Status != tt.wantStatus {
				t.Errorf("body status = %q, want %q", body.Status, tt.wantStatus)
			}
			if strings.Contains(response.Body.String(), "private-password") {
				t.Error("response exposes database credentials")
			}
		})
	}
}

func TestHealthTimeout(t *testing.T) {
	handler := New(pingFunc(func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}))
	response := httptest.NewRecorder()
	started := time.Now()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", response.Code)
	}
	if time.Since(started) > maxHealthTestDuration {
		t.Error("database check exceeded its timeout")
	}
}

func TestHealthUsesRequestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	handler := New(pingFunc(func(ctx context.Context) error {
		if !errors.Is(ctx.Err(), context.Canceled) {
			t.Error("database check lost request cancellation")
		}
		return ctx.Err()
	}))
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil).WithContext(ctx)
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", response.Code)
	}
}
