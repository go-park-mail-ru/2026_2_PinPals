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

	switch parts[3] {
	case "register":
		h.register(w, r)
	case "login":
		h.login(w, r)
	case "logout":
		h.logout(w, r)
	default:
		writeError(w, http.StatusNotFound, "маршрут не найден")
	}
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	payload, ok := readAuthPayload(w, r)
	if !ok {
		return
	}

	response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.auth.Register(ctx, payload)
	})
	if ok {
		writeRPCJSON(w, http.StatusCreated, response)
	}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	payload, ok := readAuthPayload(w, r)
	if !ok {
		return
	}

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
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	_, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.auth.Logout(ctx, emptyPayload())
	})
	if !ok {
		return
	}

	middleware.ClearAuthCookies(w, h.cfg.secureCookies)
	w.WriteHeader(http.StatusNoContent)
}

func readAuthPayload(w http.ResponseWriter, r *http.Request) (*structpb.Struct, bool) {
	body, ok := readJSONMap(w, r)
	if !ok {
		return nil, false
	}

	payload, err := newPayload(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректные данные запроса")
		return nil, false
	}

	return payload, true
}

func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}

	methodNotAllowed(w)
	return false
}
