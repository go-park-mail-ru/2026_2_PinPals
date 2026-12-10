package auth

import (
	"context"
	"net/http"
	"time"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	authv1 "2026_2_PinPals/gen/auth/v1"
	date "2026_2_PinPals/gen/google/type/date"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/protobuf/types/known/emptypb"
)

type Handler struct {
	client        authv1.AuthServiceClient
	rpc           handler.RPC
	tokenTTL      time.Duration
	secureCookies bool
}

func NewHandler(client authv1.AuthServiceClient, rpc handler.RPC, tokenTTL time.Duration, secureCookies bool) *Handler {
	return &Handler{
		client:        client,
		rpc:           rpc,
		tokenTTL:      tokenTTL,
		secureCookies: secureCookies,
	}
}

func (h *Handler) ServeAuth(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) != 4 {
		handler.WriteError(w, http.StatusNotFound, "маршрут не найден")
		return
	}

	switch parts[3] {
	case "register":
		h.handleRegister(w, r)
	case "login":
		h.handleLogin(w, r)
	case "logout":
		h.handleLogout(w, r)
	default:
		handler.WriteError(w, http.StatusNotFound, "маршрут не найден")
	}
}

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		handler.MethodNotAllowed(w)
		return
	}

	body, ok := handler.ReadJSON[dto.RegisterHTTPRequest](w, r)
	if !ok {
		return
	}

	birthDate, err := parseBirthDate(body.BirthDate)
	if err != nil {
		handler.WriteError(w, http.StatusBadRequest, "некорректная дата рождения")
		return
	}

	request := &authv1.RegisterRequest{
		Name:        body.Name,
		UserTag:     body.UserTag,
		BirthDate:   birthDate,
		Password:    body.Password,
		Description: dto.CloneString(body.Description),
		AvatarUrl:   dto.CloneString(body.AvatarURL),
	}

	response, ok := handler.CallRPC(
		h.rpc,
		w,
		r,
		request,
		func(ctx context.Context, value *authv1.RegisterRequest) (*authv1.AuthSessionResponse, error) {
			return h.client.Register(ctx, value)
		},
	)
	if !ok {
		return
	}

	if !h.setAuthSessionCookies(w, response, "не удалось завершить регистрацию") {
		return
	}

	// Сохраняем прежний HTTP-ответ регистрации: 201 и объект пользователя.
	// JWT передаётся только в HttpOnly cookie и не попадает в JSON.
	handler.WriteJSON(w, http.StatusCreated, dto.AuthUserToHTTP(response.GetUser()))
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		handler.MethodNotAllowed(w)
		return
	}

	body, ok := handler.ReadJSON[dto.LoginHTTPRequest](w, r)
	if !ok {
		return
	}

	request := &authv1.LoginRequest{
		UserTag:  body.UserTag,
		Password: body.Password,
	}

	response, ok := handler.CallRPC(
		h.rpc,
		w,
		r,
		request,
		func(ctx context.Context, value *authv1.LoginRequest) (*authv1.AuthSessionResponse, error) {
			return h.client.Login(ctx, value)
		},
	)
	if !ok {
		return
	}

	if !h.setAuthSessionCookies(w, response, "не удалось выполнить вход") {
		return
	}

	handler.WriteJSON(w, http.StatusOK, map[string]any{
		"user": dto.AuthUserToHTTP(response.GetUser()),
	})
}

func (h *Handler) setAuthSessionCookies(
	w http.ResponseWriter,
	response *authv1.AuthSessionResponse,
	failureMessage string,
) bool {
	if response == nil || response.GetToken() == "" {
		handler.WriteError(w, http.StatusBadGateway, "сервис авторизации вернул пустой токен")
		return false
	}
	if response.GetUser() == nil {
		handler.WriteError(w, http.StatusBadGateway, "сервис авторизации не вернул пользователя")
		return false
	}

	csrfToken, err := middleware.NewCSRFToken()
	if err != nil {
		h.rpc.Logger.Error("failed to generate CSRF token", "error", err)
		handler.WriteError(w, http.StatusInternalServerError, failureMessage)
		return false
	}

	middleware.SetAuthCookies(
		w,
		response.GetToken(),
		csrfToken,
		h.tokenTTL,
		h.secureCookies,
	)
	return true
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		handler.MethodNotAllowed(w)
		return
	}

	request := &authv1.LogoutRequest{}
	_, ok := handler.CallRPC(
		h.rpc,
		w,
		r,
		request,
		func(ctx context.Context, value *authv1.LogoutRequest) (*emptypb.Empty, error) {
			return h.client.Logout(ctx, value)
		},
	)
	if ok {
		middleware.ClearAuthCookies(w, h.secureCookies)
		w.WriteHeader(http.StatusNoContent)
	}
}

func parseBirthDate(value string) (*date.Date, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, value)
	}
	if err != nil {
		return nil, err
	}

	return &date.Date{
		Year:  int32(parsed.Year()),
		Month: int32(parsed.Month()),
		Day:   int32(parsed.Day()),
	}, nil
}
