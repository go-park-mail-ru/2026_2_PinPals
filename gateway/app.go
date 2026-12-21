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

	"2026_2_PinPals/gateway/handler"
	"2026_2_PinPals/gateway/handler/auth"
	"2026_2_PinPals/gateway/handler/chat"
	"2026_2_PinPals/gateway/handler/festival"
	"2026_2_PinPals/gateway/handler/pin"
	"2026_2_PinPals/gateway/handler/social"
	"2026_2_PinPals/gateway/handler/user"
	ws "2026_2_PinPals/gateway/websocket"
	authv1 "2026_2_PinPals/gen/auth/v1"
	chatv1 "2026_2_PinPals/gen/chat/v1"
	festivalv1 "2026_2_PinPals/gen/festival/v1"
	pinv1 "2026_2_PinPals/gen/pin/v1"
	socialv1 "2026_2_PinPals/gen/social/v1"
	userv1 "2026_2_PinPals/gen/user/v1"
	"2026_2_PinPals/pkg/middleware"
	"2026_2_PinPals/pkg/server"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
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

	// Подключение к Auth Service.
	authConn, err := dialService(cfg.authGRPCAddr)
	if err != nil {
		return fmt.Errorf(
			"connect to auth service: %w",
			err,
		)
	}
	defer authConn.Close()

	// Подключение к Pin Service.
	pinConn, err := dialService(cfg.pinGRPCAddr)
	if err != nil {
		return fmt.Errorf(
			"connect to pin service: %w",
			err,
		)
	}
	defer pinConn.Close()

	// Подключение к User Service.
	userConn, err := dialService(cfg.userGRPCAddr)
	if err != nil {
		return fmt.Errorf(
			"connect to user service: %w",
			err,
		)
	}
	defer userConn.Close()

	// Подключение к Chat Service.
	chatConn, err := dialService(cfg.chatGRPCAddr)
	if err != nil {
		return fmt.Errorf(
			"connect to chat service: %w",
			err,
		)
	}
	defer chatConn.Close()

	socialConn, err := dialService(cfg.socialGRPCAddr)
	if err != nil {
		return fmt.Errorf("connect to social service: %w", err)
	}
	defer socialConn.Close()

	rpc := handler.RPC{Logger: slog.Default()}
	authHandler := auth.NewHandler(authv1.NewAuthServiceClient(authConn), rpc, cfg.tokenTTL, cfg.secureCookies)
	userHandler := user.NewHandler(userv1.NewUserServiceClient(userConn), rpc, cfg.secureCookies, cfg.baseURL)
	pinHandler := pin.NewHandler(pinv1.NewPinServiceClient(pinConn), rpc)
	chatHandler := chat.NewHandler(chatv1.NewChatServiceClient(chatConn), rpc, cfg.allowedOrigins)

	var httpHandler http.Handler = handler.Routes{
		Auth:        authHandler.ServeAuth,
		Users:       userHandler.ServeUsers,
		Pins:        pinHandler.ServePins,
		Desks:       pinHandler.ServeDesks,
		Chats:       chatHandler.ServeChats,
		PublicDesks: pinHandler.ServePublicDesks,
		Image:       pinHandler.ServeImage,
	}

	mux := http.NewServeMux()
	festival.Register(mux, festivalv1.NewFestivalServiceClient(pinConn), rpc, cfg.baseURL)
	mux.Handle("/", httpHandler)
	socialHandler := social.NewHandler(socialv1.NewSocialServiceClient(socialConn), rpc, cfg.baseURL)
	socialHandler.Register(mux)
	mux.HandleFunc("GET /api/v1/chats/ws", chatHandler.Watch)
	mux.HandleFunc("GET /api/v1/notifications/ws", socialHandler.Watch(ws.OriginCheck(cfg.allowedOrigins)))
	httpHandler = mux

	// HTTP middleware остаются только на gateway.
	httpHandler = middleware.CORS(
		cfg.allowedOrigins,
	)(httpHandler)

	httpHandler = middleware.SecurityHeaders(
		httpHandler,
	)

	httpHandler = middleware.RequestLogger(
		logger,
	)(httpHandler)

	httpServer := server.New(
		":"+cfg.port,
		httpHandler,
	)

	// RPC могут выполняться до 30 секунд.
	httpServer.WriteTimeout = 35 * time.Second

	shutdownCtx, stop := signal.NotifyContext(
		ctx,
		os.Interrupt,
		syscall.SIGTERM,
	)

	defer stop()

	errCh := make(chan error, 1)

	go func() {
		logger.Info(
			"gateway started",
			"port",
			cfg.port,
		)

		err := httpServer.ListenAndServe()

		if err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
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

	shutdownCtxHTTP, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	if err := httpServer.Shutdown(shutdownCtxHTTP); err != nil {
		return fmt.Errorf(
			"shutdown gateway: %w",
			err,
		)
	}

	logger.Info("gateway stopped")

	return nil
}

func dialService(address string) (*grpc.ClientConn, error) {
	return grpc.NewClient(
		address,
		grpc.WithTransportCredentials(
			insecure.NewCredentials(),
		),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallSendMsgSize(16<<20),
			grpc.MaxCallRecvMsgSize(16<<20),
		),
	)
}
