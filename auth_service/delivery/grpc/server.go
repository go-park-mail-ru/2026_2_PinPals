package grpc

import (
	"context"
	"errors"
	"log/slog"

	"2026_2_PinPals/auth_service/domain"
	"2026_2_PinPals/auth_service/usecase"
	authv1 "2026_2_PinPals/gen/auth/v1"
	"2026_2_PinPals/pkg/grpcapi"
	"2026_2_PinPals/pkg/grpcmiddleware"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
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

func (s *Server) Register(
	ctx context.Context,
	request *authv1.RegisterRequest,
) (*authv1.AuthSessionResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "некорректные данные регистрации")
	}

	birthDate, err := grpcapi.TimeFromDate(request.BirthDate)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "некорректная дата рождения")
	}

	user, err := s.service.Register(ctx, domain.RegisterInput{
		Name:        request.GetName(),
		UserTag:     request.GetUserTag(),
		BirthDate:   birthDate,
		Password:    request.GetPassword(),
		Description: optionalString(request.Description),
		AvatarURL:   optionalString(request.AvatarUrl),
	})
	if err != nil {
		return nil, registerError(err)
	}

	token, err := s.tokens.Issue(user.ID)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to issue token after registration", "error", err)
		return nil, status.Error(codes.Internal, "не удалось завершить регистрацию")
	}

	return &authv1.AuthSessionResponse{
		Token: token,
		User:  s.toProtoAuthUser(user),
	}, nil
}

func (s *Server) Login(
	ctx context.Context,
	request *authv1.LoginRequest,
) (*authv1.AuthSessionResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "некорректные учётные данные")
	}

	user, err := s.service.Login(ctx, domain.LoginInput{
		UserTag:  request.GetUserTag(),
		Password: request.GetPassword(),
	})
	if err != nil {
		return nil, loginError(err)
	}

	token, err := s.tokens.Issue(user.ID)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to issue token after login", "error", err)
		return nil, status.Error(codes.Internal, "не удалось выполнить вход")
	}

	return &authv1.AuthSessionResponse{
		Token: token,
		User:  s.toProtoAuthUser(user),
	}, nil
}

func (s *Server) Logout(
	ctx context.Context,
	_ *authv1.LogoutRequest,
) (*emptypb.Empty, error) {
	if _, err := grpcmiddleware.UserID(ctx, s.tokens, false, true); err != nil {
		return nil, err
	}

	token := grpcmiddleware.AccessToken(ctx)
	if token == "" {
		return nil, status.Error(codes.Unauthenticated, "не авторизован")
	}

	if err := s.tokens.Revoke(ctx, token); err != nil {
		s.logger.ErrorContext(ctx, "failed to revoke access token", "error", err)
		return nil, status.Error(codes.Internal, "не удалось выйти из аккаунта")
	}

	return &emptypb.Empty{}, nil
}

func registerError(err error) error {
	var validation *domain.ValidationErrors

	switch {
	case errors.As(err, &validation):
		return grpcapi.NewValidationError(codes.InvalidArgument, "ошибка_валидации", validation.Fields)
	case errors.Is(err, domain.ErrUserTagExists):
		return grpcapi.NewConflictError("конфликт", map[string]string{"user_tag": "уже существует"})
	default:
		return status.Error(codes.Internal, "не удалось зарегистрировать пользователя")
	}
}

func loginError(err error) error {
	var validation *domain.ValidationErrors

	switch {
	case errors.As(err, &validation):
		return grpcapi.NewValidationError(codes.InvalidArgument, "ошибка_валидации", validation.Fields)
	case errors.Is(err, domain.ErrValidation):
		return status.Error(codes.InvalidArgument, "заполните обязательные поля")
	case errors.Is(err, domain.ErrInvalidCredentials):
		return status.Error(codes.Unauthenticated, "неверный логин или пароль")
	default:
		return status.Error(codes.Internal, "не удалось выполнить вход")
	}
}
