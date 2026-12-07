package gateway

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	authv1 "2026_2_PinPals/gen/auth/v1"
	chatv1 "2026_2_PinPals/gen/chat/v1"
	pinv1 "2026_2_PinPals/gen/pin/v1"
	userv1 "2026_2_PinPals/gen/user/v1"
)

type Handler struct {
	auth authRPC
	pin  pinRPC
	user userRPC
	chat chatRPC
	cfg  appConfig

	rpcTimeout time.Duration
	logger     *slog.Logger
}

func NewHandler(
	auth authv1.AuthServiceClient,
	pin pinv1.PinServiceClient,
	user userv1.UserServiceClient,
	chat chatv1.ChatServiceClient,
	cfg appConfig,
) *Handler {
	return &Handler{
		auth:       authClientAdapter{client: auth},
		pin:        pinClientAdapter{client: pin},
		user:       userClientAdapter{client: user},
		chat:       chatClientAdapter{client: chat},
		cfg:        cfg,
		rpcTimeout: 30 * time.Second,
		logger:     slog.Default(),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 || parts[0] != "api" || parts[1] != "v1" {
		if strings.HasPrefix(r.URL.Path, "/images/") {
			h.handleImage(w, r, strings.TrimPrefix(r.URL.Path, "/images/"))
			return
		}
		writeError(w, http.StatusNotFound, "маршрут не найден")
		return
	}

	switch parts[2] {
	case "auth":
		h.handleAuth(w, r, parts)
	case "users":
		// Публичные доски относятся к pin-service.
		// Этот маршрут проверяем до общего /users/{userID}.
		if len(parts) == 5 && parts[4] == "desks" {
			h.handlePublicDesks(w, r, parts[3])
			return
		}
		h.handleUsers(w, r, parts)
	case "pins":
		h.handlePins(w, r, parts)
	case "desks":
		h.handleDesks(w, r, parts)
	case "chats":
		h.handleChats(w, r, parts)
	default:
		writeError(w, http.StatusNotFound, "сервис не найден")
	}
}
