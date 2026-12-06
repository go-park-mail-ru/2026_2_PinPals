package grpc

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"2026_2_PinPals/auth_service/domain"
	"2026_2_PinPals/auth_service/usecase"
	authv1 "2026_2_PinPals/gen/auth/v1"
	"2026_2_PinPals/pkg/grpcapi"
	"2026_2_PinPals/pkg/grpcmiddleware"
	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type Server struct {
	authv1.UnimplementedAuthServiceServer

	service *usecase.Service
	tokens  *middleware.TokenManager
	baseURL string
	logger  *slog.Logger
}

func NewServer(
	service *usecase.Service,
	tokens *middleware.TokenManager,
	baseURL string,
	logger *slog.Logger,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}

	return &Server{
		service: service,
		tokens:  tokens,
		baseURL: baseURL,
		logger:  logger,
	}
}

type registerRequest struct {
	Name        string    `json:"name"`
	UserTag     string    `json:"user_tag"`
	BirthDate   time.Time `json:"birth_date"`
	Password    string    `json:"password"`
	Description *string   `json:"description,omitempty"`
	AvatarURL   *string   `json:"avatar_url,omitempty"`
}

type loginRequest struct {
	UserTag  string `json:"user_tag"`
	Password string `json:"password"`
}

type userResponse struct {
	ID          int       `json:"user_id"`
	Name        string    `json:"name"`
	UserTag     string    `json:"user_tag"`
	BirthDate   time.Time `json:"birth_date"`
	Description *string   `json:"description,omitempty"`
	AvatarURL   *string   `json:"avatar_url,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

func (s *Server) Register(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input registerRequest

	if err := grpcapi.Decode(request, &input); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректные данные регистрации",
		)
	}

	user, err := s.service.Register(
		ctx,
		domain.RegisterInput{
			Name:        input.Name,
			UserTag:     input.UserTag,
			BirthDate:   input.BirthDate,
			Password:    input.Password,
			Description: input.Description,
			AvatarURL:   input.AvatarURL,
		},
	)

	if err != nil {
		return nil, registerError(err)
	}

	return grpcapi.Encode(s.userResponse(user))
}

func (s *Server) Login(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input loginRequest

	if err := grpcapi.Decode(request, &input); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректные учётные данные",
		)
	}

	result, err := s.service.Login(
		ctx,
		domain.LoginInput{
			UserTag:  input.UserTag,
			Password: input.Password,
		},
		s.tokens.Issue,
	)

	if err != nil {
		return nil, loginError(err)
	}

	// JWT передаётся только внутреннему gateway.
	// В публичный JSON-ответ он не попадает.
	return grpcapi.Encode(
		map[string]any{
			"token": result.Token,
			"user":  s.userResponse(result.User),
		},
	)
}

func (s *Server) Logout(
	ctx context.Context,
	_ *structpb.Struct,
) (*structpb.Struct, error) {
	if _, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		false,
		true,
	); err != nil {
		return nil, err
	}

	token := grpcmiddleware.AccessToken(ctx)

	if token == "" {
		return nil, status.Error(
			codes.Unauthenticated,
			"не авторизован",
		)
	}

	if err := s.tokens.Revoke(ctx, token); err != nil {
		s.logger.ErrorContext(
			ctx,
			"failed to revoke access token",
			"error",
			err,
		)

		return nil, status.Error(
			codes.Internal,
			"не удалось выйти из аккаунта",
		)
	}

	return grpcapi.Encode(
		map[string]any{
			"ok": true,
		},
	)
}

func (s *Server) userResponse(
	user domain.User,
) userResponse {
	avatarURL := user.AvatarURL

	if avatarURL != nil {
		publicURL := images.PublicURL(
			s.baseURL,
			*avatarURL,
		)

		avatarURL = &publicURL
	}

	return userResponse{
		ID:          user.ID,
		Name:        user.Name,
		UserTag:     user.UserTag,
		BirthDate:   user.BirthDate,
		Description: user.Description,
		AvatarURL:   avatarURL,
		CreatedAt:   user.CreatedAt,
	}
}

func registerError(err error) error {
	var validation *domain.ValidationErrors

	switch {
	case errors.As(err, &validation):
		return grpcapi.NewValidationError(
			codes.InvalidArgument,
			"ошибка_валидации",
			validation.Fields,
		)

	case errors.Is(err, domain.ErrUserTagExists):
		return grpcapi.NewConflictError(
			"конфликт",
			map[string]string{
				"user_tag": "уже существует",
			},
		)

	default:
		return status.Error(
			codes.Internal,
			"не удалось зарегистрировать пользователя",
		)
	}
}

func loginError(err error) error {
	var validation *domain.ValidationErrors

	switch {
	case errors.As(err, &validation):
		return grpcapi.NewValidationError(
			codes.InvalidArgument,
			"ошибка_валидации",
			validation.Fields,
		)

	case errors.Is(err, domain.ErrValidation):
		return status.Error(
			codes.InvalidArgument,
			"заполните обязательные поля",
		)

	case errors.Is(err, domain.ErrInvalidCredentials):
		return status.Error(
			codes.Unauthenticated,
			"неверный логин или пароль",
		)

	default:
		return status.Error(
			codes.Internal,
			"не удалось выполнить вход",
		)
	}
}
