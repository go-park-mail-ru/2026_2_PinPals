package user_service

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
			BaseURL:  "https://users.example.test",
			ImageDir: t.TempDir(),
		},
		Auth: config.AuthConfig{
			JWTSecret: "01234567890123456789012345678901",
			TokenTTL:  24 * time.Hour,
		},
	}

	grpcServer := grpc.NewServer()
	defer grpcServer.Stop()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	RegisterGRPC(cfg, logger, &pgxpool.Pool{}, grpcServer)

	if _, ok := grpcServer.GetServiceInfo()["user.v1.UserService"]; !ok {
		t.Fatal("UserService was not registered")
	}
}
