package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestNewRejectsInvalidSettingsWithoutExposingSecrets(t *testing.T) {
	tests := []string{
		"postgres://user:private-password%invalid@localhost/studapp",
		"postgres://user:private-password@localhost/studapp?sslmode=invalid",
	}
	for _, databaseURL := range tests {
		database, err := New(context.Background(), databaseURL)
		if database != nil {
			database.Close()
			t.Error("constructor returned a pool with invalid settings")
		}
		if err == nil {
			t.Fatal("constructor accepted invalid settings")
		}
		if strings.Contains(err.Error(), databaseURL) || strings.Contains(err.Error(), "private-password") {
			t.Error("configuration error exposes database credentials")
		}
	}
}

func TestNewHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	database, err := New(ctx, "postgres://user:private-password@localhost/studapp?sslmode=disable")
	if database != nil {
		database.Close()
		t.Error("constructor returned a pool after cancellation")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context cancellation", err)
	}
	if strings.Contains(err.Error(), "private-password") {
		t.Error("cancellation error exposes database credentials")
	}
}
