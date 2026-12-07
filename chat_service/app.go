package chat_service

import (
	"context"
	"log/slog"
	"time"

	grpcdelivery "2026_2_PinPals/chat_service/delivery/grpc"

	chatv1 "2026_2_PinPals/gen/chat/v1"

	"2026_2_PinPals/chat_service/repository"
	"2026_2_PinPals/chat_service/usecase"

	"2026_2_PinPals/pkg/config"
	"2026_2_PinPals/pkg/middleware"
	"2026_2_PinPals/pkg/server"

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

	service := usecase.NewService(
		repository.NewRepository(pool),
	)

	chatServer := grpcdelivery.NewServer(
		service,
		tokens,
		cfg.App.BaseURL,
		logger,
	)

	chatv1.RegisterChatServiceServer(
		registrar,
		grpcdelivery.NewGRPCAdapter(chatServer),
	)

	return chatServer.CloseAll
}

func Run(ctx context.Context) error {
	return server.RunGRPC(
		ctx,
		RegisterGRPC,
	)
}
