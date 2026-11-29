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

	"2026_2_PinPals/gen/proxy/v1"
	"2026_2_PinPals/pkg/config"
	"2026_2_PinPals/pkg/database"
	"2026_2_PinPals/pkg/grpcbridge"
	"2026_2_PinPals/pkg/metrics"
	"2026_2_PinPals/pkg/middleware"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
)

func RunGRPC(
	ctx context.Context,
	registerRoutes func(
		cfg *config.Config,
		logger *slog.Logger,
		pool *pgxpool.Pool,
		mux *http.ServeMux,
	) func(),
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

	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	cleanup := registerRoutes(cfg, logger, pool, mux)

	if cleanup != nil {
		defer cleanup()
	}

	var handler http.Handler = metrics.Middleware(mux)

	handler = middleware.CORS(
		cfg.CORS.AllowedOrigins,
	)(handler)

	handler = middleware.SecurityHeaders(handler)

	handler = middleware.RequestLogger(logger)(handler)

	// 7. Создаём gRPC-сервер.
	grpcServer := grpc.NewServer(
		grpc.MaxRecvMsgSize(grpcbridge.MaxGRPCMessageSize),
		grpc.MaxSendMsgSize(grpcbridge.MaxGRPCMessageSize),
	)

	proxyv1.RegisterHTTPProxyServer(
		grpcServer,
		grpcbridge.NewServer(handler),
	)

	port := os.Getenv("GRPC_PORT")
	if port == "" {
		port = "9000"
	}

	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("listen gRPC: %w", err)
	}

	metricsServer := metrics.NewServer(":" + cfg.App.MetricsPort)

	go func() {
		if err := metricsServer.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server stopped", "error", err)
		}
	}()

	defer func() {
		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if err := metricsServer.Shutdown(shutdownCtx); err != nil {
			logger.Error("metrics shutdown failed", "error", err)
		}
	}()

	shutdownCtx, stop := signal.NotifyContext(
		ctx,
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	// 11. Запускаем gRPC в отдельной горутине.
	serveErr := make(chan error, 1)

	go func() {
		logger.Info("gRPC server started", "port", port)
		serveErr <- grpcServer.Serve(listener)
	}()

	// 12. Ожидаем завершения сервера или системный сигнал.
	select {
	case <-shutdownCtx.Done():

	case err := <-serveErr:
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			grpcServer.Stop()
			return fmt.Errorf("gRPC server stopped unexpectedly: %w", err)
		}

		return nil
	}

	// 13. Graceful shutdown.
	done := make(chan struct{})

	go func() {
		grpcServer.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		logger.Warn("graceful shutdown timeout, forcing stop")
		grpcServer.Stop()
		<-done
	}

	logger.Info("gRPC server stopped")

	return nil
}
