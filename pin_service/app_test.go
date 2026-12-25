package pin_service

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
			BaseURL:  "https://pins.example.test",
			ImageDir: t.TempDir(),
		},
		Auth: config.AuthConfig{
			JWTSecret: "01234567890123456789012345678901",
			TokenTTL:  24 * time.Hour,
		},
	}

	grpcServer := grpc.NewServer()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Cleanup(RegisterGRPC(cfg, logger, &pgxpool.Pool{}, grpcServer))

	if _, ok := grpcServer.GetServiceInfo()["pin.v1.PinService"]; !ok {
		t.Fatal("PinService was not registered")
	}
}
