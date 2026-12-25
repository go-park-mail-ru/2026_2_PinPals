package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"2026_2_PinPals/pkg/config"
	"2026_2_PinPals/pkg/database"
	"2026_2_PinPals/pkg/grpcmiddleware"
	"2026_2_PinPals/pkg/metrics"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
)

const maxGRPCMessageSize = 16 << 20

type GRPCRegistrar func(
	cfg *config.Config,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	registrar grpc.ServiceRegistrar,
) func()

func RunGRPC(
	ctx context.Context,
	register GRPCRegistrar,
) error {
	cfg := config.MustLoad()

	logger := slog.New(
		slog.NewJSONHandler(
			os.Stdout,
			&slog.HandlerOptions{
				Level: cfg.App.SlogLevel(),
			},
		),
	)

	pool, err := database.NewPostgresPool(
		ctx,
		cfg.Postgres.DSN(),
		logger,
	)
	if err != nil {
		return fmt.Errorf("setup database: %w", err)
	}

	defer pool.Close()

	metrics.RegisterPool(pool)

	grpcServer := grpc.NewServer(
		grpc.MaxRecvMsgSize(maxGRPCMessageSize),
		grpc.MaxSendMsgSize(maxGRPCMessageSize),
		grpc.UnaryInterceptor(
			grpcmiddleware.RequestIDUnaryServerInterceptor(),
		),
		grpc.StreamInterceptor(
			grpcmiddleware.RequestIDStreamServerInterceptor(),
		),
	)

	// Регистрируем конкретный сервис.
	cleanup := register(
		cfg,
		logger,
		pool,
		grpcServer,
	)

	defer func() {
		if cleanup != nil {
			cleanup()
		}
	}()

	port := os.Getenv("GRPC_PORT")

	if port == "" {
		port = "9000"
	}

	listener, err := net.Listen(
		"tcp",
		":"+port,
	)
	if err != nil {
		return fmt.Errorf("listen gRPC: %w", err)
	}

	// Метрики остаются доступны Prometheus.
	metricsServer := metrics.NewServer(
		":" + cfg.App.MetricsPort,
	)

	go func() {
		if err := metricsServer.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			logger.Error(
				"metrics server stopped",
				"error",
				err,
			)
		}
	}()

	shutdownCtx, stop := signal.NotifyContext(
		ctx,
		os.Interrupt,
		syscall.SIGTERM,
	)

	defer stop()

	serveErr := make(chan error, 1)

	go func() {
		logger.Info(
			"gRPC service started",
			"port",
			port,
		)

		serveErr <- grpcServer.Serve(listener)
	}()

	select {
	case <-shutdownCtx.Done():

	case err := <-serveErr:
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			grpcServer.Stop()

			return fmt.Errorf(
				"gRPC server stopped unexpectedly: %w",
				err,
			)
		}
	}

	// Закрываем долгоживущие потоки, например WebSocket чатов.
	if cleanup != nil {
		cleanup()
		cleanup = nil
	}

	shutdownCtxHTTP, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	if err := metricsServer.Shutdown(shutdownCtxHTTP); err != nil {
		logger.Error(
			"metrics shutdown failed",
			"error",
			err,
		)
	}

	done := make(chan struct{})

	go func() {
		grpcServer.GracefulStop()
		close(done)
	}()

	select {
	case <-done:

	case <-time.After(10 * time.Second):
		logger.Warn("graceful gRPC shutdown timed out")
		grpcServer.Stop()
		<-done
	}

	logger.Info("gRPC service stopped")

	return nil
}
