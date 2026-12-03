package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"2026_2_PinPals/pkg/grpcbridge"
	"2026_2_PinPals/pkg/middleware"
	"2026_2_PinPals/pkg/server"
)

func Run(ctx context.Context) error {
	cfg := loadConfig()

	logger := slog.New(
		slog.NewJSONHandler(
			os.Stdout,
			&slog.HandlerOptions{
				Level: cfg.logLevel,
			},
		),
	)

	// Подключаемся к внутренним сервисам.
	authConn, err := grpcbridge.Dial(ctx, cfg.authGRPCAddr)
	if err != nil {
		return fmt.Errorf("connect to auth service: %w", err)
	}
	defer authConn.Close()

	pinConn, err := grpcbridge.Dial(ctx, cfg.pinGRPCAddr)
	if err != nil {
		return fmt.Errorf("connect to pin service: %w", err)
	}
	defer pinConn.Close()

	userConn, err := grpcbridge.Dial(ctx, cfg.userGRPCAddr)
	if err != nil {
		return fmt.Errorf("connect to user service: %w", err)
	}
	defer userConn.Close()

	// Создаём HTTP-обработчик Gateway.
	handler := NewHandler(
		grpcbridge.NewClient(authConn),
		grpcbridge.NewClient(pinConn),
		grpcbridge.NewClient(userConn),
	)

	// Применяем middleware к HTTP-обработчику.
	var httpHandler http.Handler = handler

	httpHandler = middleware.CORS(
		cfg.allowedOrigins,
	)(httpHandler)

	httpHandler = middleware.SecurityHeaders(httpHandler)

	httpHandler = middleware.RequestLogger(logger)(httpHandler)

	// Создаём HTTP-сервер.
	httpServer := server.New(
		":"+cfg.port,
		httpHandler,
	)

	shutdownCtx, stop := signal.NotifyContext(
		ctx,
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	errCh := make(chan error, 1)

	go func() {
		logger.Info("gateway started", "port", cfg.port)

		err := httpServer.ListenAndServe()

		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}

		errCh <- nil
	}()

	select {
	case <-shutdownCtx.Done():

	case err := <-errCh:
		if err != nil {
			return err
		}
		return nil
	}

	shutdownRequestCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := httpServer.Shutdown(shutdownRequestCtx); err != nil {
		return fmt.Errorf("shutdown gateway: %w", err)
	}

	logger.Info("gateway stopped")

	return nil
}
