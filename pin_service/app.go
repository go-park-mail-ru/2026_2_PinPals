package pin_service

import (
	"context"
	"log/slog"
	"time"

	pb "2026_2_PinPals/gen/festival/v1"
	pinv1 "2026_2_PinPals/gen/pin/v1"
	grpcdelivery "2026_2_PinPals/pin_service/delivery/grpc"
	"2026_2_PinPals/pin_service/repository"
	"2026_2_PinPals/pin_service/usecase"
	"2026_2_PinPals/pkg/config"
	"2026_2_PinPals/pkg/images"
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

	repo := repository.NewRepository(pool)

	storage := images.NewStorage(cfg.App.ImageDir)

	pinUseCase := usecase.NewService(repo)

	deskUseCase := usecase.NewDeskService(
		repo,
		storage,
	)

	likeUseCase := usecase.NewLikeService(repo)

	searchUseCase := usecase.NewSearchService(repo)

	pinv1.RegisterPinServiceServer(
		registrar,
		grpcdelivery.NewServer(
			pinUseCase,
			deskUseCase,
			likeUseCase,
			searchUseCase,
			tokens,
			storage,
			cfg.App.ImageDir,
			cfg.App.BaseURL,
			logger,
		),
	)

	festivals := usecase.NewFestivals(repo)
	pb.RegisterFestivalServiceServer(registrar, &grpcdelivery.FestivalServer{Service: festivals, Tokens: tokens})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := festivals.SettleDue(ctx); err != nil && ctx.Err() == nil {
					logger.Error("festival settlement", "error", err)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}

func Run(ctx context.Context) error {
	return server.RunGRPC(
		ctx,
		RegisterGRPC,
	)
}
