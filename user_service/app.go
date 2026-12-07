package user_service

import (
	"context"
	"log/slog"
	"time"

	userv1 "2026_2_PinPals/gen/user/v1"

	"2026_2_PinPals/pkg/config"
	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/pkg/middleware"
	"2026_2_PinPals/pkg/server"

	grpcdelivery "2026_2_PinPals/user_service/delivery/grpc"
	"2026_2_PinPals/user_service/repository"
	"2026_2_PinPals/user_service/usecase"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
)

func RegisterGRPC(
	cfg *config.Config,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	registrar grpc.ServiceRegistrar,
) func() {
	tokens := middleware.NewTokenManager(
		[]byte(cfg.Auth.JWTSecret),
		int64(cfg.Auth.TokenTTL/time.Second),
		middleware.WithRevocationStore(
			middleware.NewPostgresTokenStore(pool),
		),
	)

	repo := repository.NewRepository(pool)

	service := usecase.NewService(repo)

	search := usecase.NewSearchService(repo)

	subscriptions := usecase.NewSubscriptionService(repo)

	legacyServer := grpcdelivery.NewServer(
		service,
		search,
		subscriptions,
		tokens,
		images.NewStorage(cfg.App.ImageDir),
		cfg.App.BaseURL,
		logger,
	)

	userv1.RegisterUserServiceServer(
		registrar,
		grpcdelivery.NewGRPCAdapter(legacyServer),
	)

	return nil
}

func Run(ctx context.Context) error {
	return server.RunGRPC(
		ctx,
		RegisterGRPC,
	)
}
