package chat_service

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"2026_2_PinPals/pkg/config"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
)

func TestRegisterGRPC(t *testing.T) {
	cfg := &config.Config{
		App: config.AppConfig{
			BaseURL: "https://chat.example.test",
		},
		Auth: config.AuthConfig{
			JWTSecret: "01234567890123456789012345678901",
			TokenTTL:  24 * time.Hour,
		},
	}

	grpcServer := grpc.NewServer()
	defer grpcServer.Stop()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	pool, err := pgxpool.New(t.Context(), "postgres://localhost:1/test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	cleanup := RegisterGRPC(cfg, logger, pool, grpcServer)
	defer cleanup()

	if _, ok := grpcServer.GetServiceInfo()["chat.v1.ChatService"]; !ok {
		t.Fatal("ChatService was not registered")
	}
}
