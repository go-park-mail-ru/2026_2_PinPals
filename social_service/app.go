package social_service

import (
	"log/slog"
	"time"

	socialv1 "2026_2_PinPals/gen/social/v1"
	"2026_2_PinPals/pkg/config"
	"2026_2_PinPals/pkg/database"
	"2026_2_PinPals/pkg/middleware"
	delivery "2026_2_PinPals/social_service/delivery/grpc"
	"2026_2_PinPals/social_service/repository"
	"2026_2_PinPals/social_service/usecase"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
)

func RegisterGRPC(cfg *config.Config, _ *slog.Logger, pool *pgxpool.Pool, registrar grpc.ServiceRegistrar) func() {
	tokens := middleware.NewTokenManager(
		[]byte(cfg.Auth.JWTSecret),
		int64(cfg.Auth.TokenTTL/time.Second),
		middleware.WithRevocationStore(middleware.NewPostgresTokenStore(pool)),
	)
	events, stop := database.Listen(pool, "social_events")
	service := usecase.NewService(repository.NewPostgres(pool))
	srv := delivery.NewServer(service, tokens)
	srv.Events = events
	socialv1.RegisterSocialServiceServer(registrar, srv)
	return stop
}
