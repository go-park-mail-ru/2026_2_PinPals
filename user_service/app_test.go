package user_service

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"2026_2_PinPals/pkg/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRegisterRoutesIncludesPublicUserProfile(t *testing.T) {
	cfg := &config.Config{
		App:  config.AppConfig{BaseURL: "https://users.example.test", ImageDir: t.TempDir()},
		Auth: config.AuthConfig{JWTSecret: "01234567890123456789012345678901", TokenTTL: 24 * time.Hour},
	}
	mux := http.NewServeMux()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	RegisterRoutes(cfg, logger, &pgxpool.Pool{}, mux)

	for _, tc := range []struct {
		path    string
		pattern string
	}{
		{path: "/api/v1/users/42", pattern: "GET /api/v1/users/{userID}"},
		{path: "/api/v1/users/me", pattern: "GET /api/v1/users/me"},
		{path: "/api/v1/users/search", pattern: "GET /api/v1/users/search"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			_, pattern := mux.Handler(req)
			if pattern != tc.pattern {
				t.Fatalf("route %s resolved to %q, want %q", tc.path, pattern, tc.pattern)
			}
		})
	}
}
