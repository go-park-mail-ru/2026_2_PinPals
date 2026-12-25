package gateway

import (
	"log/slog"
	"os"
	"strings"
	"time"
)

type appConfig struct {
	port           string
	logLevel       slog.Level
	allowedOrigins []string
	baseURL        string
	tokenTTL       time.Duration
	secureCookies  bool

	authGRPCAddr   string
	pinGRPCAddr    string
	userGRPCAddr   string
	chatGRPCAddr   string
	socialGRPCAddr string
}

func loadConfig() appConfig {
	baseURL := strings.TrimRight(
		env("APP_BASE_URL", "http://localhost:8000"),
		"/",
	)

	return appConfig{
		port: env("APP_PORT", "8000"),

		logLevel: parseLogLevel(
			env("LOG_LEVEL", "info"),
		),

		allowedOrigins: envList(
			"CORS_ALLOWED_ORIGINS",
			[]string{"http://localhost:3000"},
		),

		baseURL: baseURL,

		tokenTTL: envDuration(
			"AUTH_TOKEN_TTL",
			24*time.Hour,
		),

		secureCookies: strings.HasPrefix(
			strings.ToLower(baseURL),
			"https://",
		),

		authGRPCAddr: env(
			"AUTH_GRPC_ADDR",
			"auth_service:9000",
		),

		pinGRPCAddr: env(
			"PIN_GRPC_ADDR",
			"pin_service:9000",
		),

		userGRPCAddr: env(
			"USER_GRPC_ADDR",
			"user_service:9000",
		),

		socialGRPCAddr: env("SOCIAL_GRPC_ADDR", "social_service:9000"),

		chatGRPCAddr: env(
			"CHAT_GRPC_ADDR",
			"chat_service:9000",
		),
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

func envDuration(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))

	if value == "" {
		return fallback
	}

	duration, err := time.ParseDuration(value)

	if err != nil || duration < time.Second {
		return fallback
	}

	return duration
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
