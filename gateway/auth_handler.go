package gateway

import (
	"context"
	"net/http"
	"time"

	authv1 "2026_2_PinPals/gen/auth/v1"
	date "2026_2_PinPals/gen/google/type/date"
	"2026_2_PinPals/pkg/middleware"
	"google.golang.org/protobuf/types/known/emptypb"
)

type registerHTTPRequest struct {
	Name        string  `json:"name"`
	UserTag     string  `json:"user_tag"`
	BirthDate   string  `json:"birth_date"`
	Password    string  `json:"password"`
	Description *string `json:"description,omitempty"`
	AvatarURL   *string `json:"avatar_url,omitempty"`
}

type loginHTTPRequest struct {
	UserTag  string `json:"user_tag"`
	Password string `json:"password"`
}

func (h *Handler) handleAuth(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) != 4 {
		writeError(w, http.StatusNotFound, "маршрут не найден")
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
		writeError(w, http.StatusNotFound, "маршрут не найден")
	}
}

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	body, ok := readJSON[registerHTTPRequest](w, r)
	if !ok {
		return
	}

	birthDate, err := parseBirthDate(body.BirthDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректная дата рождения")
		return
	}

	request := &authv1.RegisterRequest{
		Name:        body.Name,
		UserTag:     body.UserTag,
		BirthDate:   birthDate,
		Password:    body.Password,
		Description: cloneString(body.Description),
		AvatarUrl:   cloneString(body.AvatarURL),
	}

	response, ok := callRPC(
		h,
		w,
		r,
		request,
		func(ctx context.Context, value *authv1.RegisterRequest) (*authv1.AuthSessionResponse, error) {
			return h.auth.Register(ctx, value)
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
	writeJSON(w, http.StatusCreated, authUserToHTTP(response.GetUser()))
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	body, ok := readJSON[loginHTTPRequest](w, r)
	if !ok {
		return
	}

	request := &authv1.LoginRequest{
		UserTag:  body.UserTag,
		Password: body.Password,
	}

	response, ok := callRPC(
		h,
		w,
		r,
		request,
		func(ctx context.Context, value *authv1.LoginRequest) (*authv1.AuthSessionResponse, error) {
			return h.auth.Login(ctx, value)
		},
	)
	if !ok {
		return
	}

	if !h.setAuthSessionCookies(w, response, "не удалось выполнить вход") {
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user": authUserToHTTP(response.GetUser()),
	})
}

func (h *Handler) setAuthSessionCookies(
	w http.ResponseWriter,
	response *authv1.AuthSessionResponse,
	failureMessage string,
) bool {
	if response == nil || response.GetToken() == "" {
		writeError(w, http.StatusBadGateway, "сервис авторизации вернул пустой токен")
		return false
	}
	if response.GetUser() == nil {
		writeError(w, http.StatusBadGateway, "сервис авторизации не вернул пользователя")
		return false
	}

	csrfToken, err := middleware.NewCSRFToken()
	if err != nil {
		h.logger.Error("failed to generate CSRF token", "error", err)
		writeError(w, http.StatusInternalServerError, failureMessage)
		return false
	}

	middleware.SetAuthCookies(
		w,
		response.GetToken(),
		csrfToken,
		h.cfg.tokenTTL,
		h.cfg.secureCookies,
	)
	return true
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	request := &authv1.LogoutRequest{}
	_, ok := callRPC(
		h,
		w,
		r,
		request,
		func(ctx context.Context, value *authv1.LogoutRequest) (*emptypb.Empty, error) {
			return h.auth.Logout(ctx, value)
		},
	)
	if ok {
		middleware.ClearAuthCookies(w, h.cfg.secureCookies)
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
