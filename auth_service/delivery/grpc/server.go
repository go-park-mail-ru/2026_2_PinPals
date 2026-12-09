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
	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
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

	birthDate, err := timeFromDate(request.BirthDate)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "некорректная дата рождения")
	}

	result, err := s.service.Register(ctx, domain.RegisterInput{
		Name:        request.GetName(),
		UserTag:     request.GetUserTag(),
		BirthDate:   birthDate,
		Password:    request.GetPassword(),
		Description: optionalString(request.Description),
		AvatarURL:   optionalString(request.AvatarUrl),
	}, s.tokens.Issue)
	if err != nil {
		return nil, registerError(err)
	}

	return &authv1.AuthSessionResponse{
		Token: result.Token,
		User:  s.authUserFromDomain(result.User),
	}, nil
}

func (s *Server) Login(
	ctx context.Context,
	request *authv1.LoginRequest,
) (*authv1.AuthSessionResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "некорректные учётные данные")
	}

	result, err := s.service.Login(ctx, domain.LoginInput{
		UserTag:  request.GetUserTag(),
		Password: request.GetPassword(),
	}, s.tokens.Issue)
	if err != nil {
		return nil, loginError(err)
	}

	return &authv1.AuthSessionResponse{
		Token: result.Token,
		User:  s.authUserFromDomain(result.User),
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

func (s *Server) authUserFromDomain(user domain.User) *authv1.AuthUser {
	avatarURL := user.AvatarURL
	if avatarURL != nil {
		publicURL := images.PublicURL(s.baseURL, *avatarURL)
		avatarURL = &publicURL
	}

	response := &authv1.AuthUser{
		UserId:    int32(user.ID),
		Name:      user.Name,
		UserTag:   user.UserTag,
		BirthDate: dateFromTime(user.BirthDate),
		CreatedAt: timestamppb.New(user.CreatedAt),
	}
	if user.Description != nil {
		response.Description = user.Description
	}
	if avatarURL != nil {
		response.AvatarUrl = avatarURL
	}
	return response
}

func optionalString(value *string) *string {
	if value == nil {
		return nil
	}
	result := *value
	return &result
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
