package gateway

import (
	"log/slog"
	"os"
	"strings"
)

type appConfig struct {
	port           string
	logLevel       slog.Level
	allowedOrigins []string

	authGRPCAddr string
	pinGRPCAddr  string
	userGRPCAddr string
}

func loadConfig() appConfig {
	return appConfig{
		port:           env("APP_PORT", "8000"),
		logLevel:       parseLogLevel(env("LOG_LEVEL", "info")),
		allowedOrigins: envList("CORS_ALLOWED_ORIGINS", []string{"http://localhost:3000"}),

		authGRPCAddr: env("AUTH_GRPC_ADDR", "auth_service:9000"),
		pinGRPCAddr:  env("PIN_GRPC_ADDR", "pin_service:9000"),
		userGRPCAddr: env("USER_GRPC_ADDR", "user_service:9000"),
	}
}

func env(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envList(key string, fallback []string) []string {
	value := os.Getenv(key)
	if strings.TrimSpace(value) == "" {
		return fallback
	}

	var result []string

	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			result = append(result, item)
		}
	}

	if len(result) == 0 {
		return fallback
	}

	return result
}

func parseLogLevel(value string) slog.Level {
	switch strings.ToLower(value) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
