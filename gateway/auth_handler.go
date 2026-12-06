package gateway

import (
	"context"
	"net/http"

	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/protobuf/types/known/structpb"
)

func (h *Handler) handleAuth(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) != 4 {
		writeError(w, http.StatusNotFound, "маршрут не найден")
		return
	}

	payload := emptyPayload()

	switch parts[3] {
	case "register":
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}

		body, ok := readJSONMap(w, r)
		if !ok {
			return
		}

		payload, _ = newPayload(body)

		response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.auth.Register(ctx, payload)
		})

		if ok {
			writeRPCJSON(w, http.StatusCreated, response)
		}

	case "login":
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}

		body, ok := readJSONMap(w, r)
		if !ok {
			return
		}

		payload, _ = newPayload(body)

		response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.auth.Login(ctx, payload)
		})
		if !ok {
			return
		}

		result := response.AsMap()
		token, _ := result["token"].(string)

		if token == "" {
			writeError(w, http.StatusBadGateway, "сервис авторизации вернул пустой токен")
			return
		}

		csrfToken, err := middleware.NewCSRFToken()
		if err != nil {
			h.logger.Error("failed to generate CSRF token", "error", err)
			writeError(w, http.StatusInternalServerError, "не удалось выполнить вход")
			return
		}

		middleware.SetAuthCookies(
			w,
			token,
			csrfToken,
			h.cfg.tokenTTL,
			h.cfg.secureCookies,
		)

		writeJSON(w, http.StatusOK, map[string]any{
			"user": result["user"],
		})

	case "logout":
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}

		_, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.auth.Logout(ctx, emptyPayload())
		})

		if ok {
			middleware.ClearAuthCookies(w, h.cfg.secureCookies)
			w.WriteHeader(http.StatusNoContent)
		}

	default:
		writeError(w, http.StatusNotFound, "маршрут не найден")
	}
}
