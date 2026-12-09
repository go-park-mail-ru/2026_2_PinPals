package grpc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"unicode/utf8"

	userv1 "2026_2_PinPals/gen/user/v1"
	"2026_2_PinPals/pkg/grpcapi"
	"2026_2_PinPals/pkg/grpcmiddleware"
	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/pkg/middleware"
	"2026_2_PinPals/user_service/domain"
	"2026_2_PinPals/user_service/usecase"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type imageStorage interface {
	Save(io.Reader) (string, error)
	Delete(string) error
}

type Server struct {
	userv1.UnimplementedUserServiceServer

	service      *usecase.Service
	search       *usecase.SearchService
	subscription *usecase.SubscriptionService

	tokens  *middleware.TokenManager
	storage imageStorage
	baseURL string
	logger  *slog.Logger
}

func NewServer(
	service *usecase.Service,
	search *usecase.SearchService,
	subscription *usecase.SubscriptionService,
	tokens *middleware.TokenManager,
	storage imageStorage,
	baseURL string,
	logger *slog.Logger,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}

	return &Server{
		service:      service,
		search:       search,
		subscription: subscription,
		tokens:       tokens,
		storage:      storage,
		baseURL:      baseURL,
		logger:       logger,
	}
}

func (s *Server) GetMe(
	ctx context.Context,
	_ *userv1.GetMeRequest,
) (*userv1.UserProfileResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, false)
	if err != nil {
		return nil, err
	}

	user, err := s.service.GetProfile(ctx, userID)
	if err != nil {
		return nil, userError(err, "не удалось получить профиль")
	}

	return s.userResponse(*user), nil
}

func (s *Server) GetUser(
	ctx context.Context,
	request *userv1.GetUserRequest,
) (*userv1.PublicUserResponse, error) {
	if request == nil || request.GetUserId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "некорректный идентификатор пользователя")
	}

	viewerID, err := grpcmiddleware.UserID(ctx, s.tokens, true, false)
	if err != nil {
		return nil, err
	}

	user, err := s.service.GetPublicProfile(ctx, int(request.GetUserId()), viewerID)
	if err != nil {
		return nil, userError(err, "не удалось получить профиль")
	}

	return s.publicUserResponse(*user), nil
}

func (s *Server) UpdateMe(
	ctx context.Context,
	request *userv1.UpdateMeRequest,
) (*userv1.UserProfileResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "некорректные данные профиля")
	}

	update, err := s.toUpdateInput(request)
	if err != nil {
		return nil, updateError(err)
	}

	current, err := s.service.GetProfile(ctx, userID)
	if err != nil {
		return nil, userError(err, "не удалось получить текущий профиль")
	}

	previousAvatar := ""
	if current.AvatarURL != nil {
		previousAvatar = *current.AvatarURL
	}

	newFilename := ""
	if len(request.GetAvatarData()) > 0 {
		if s.storage == nil {
			return nil, status.Error(codes.Internal, "загрузка аватара временно недоступна")
		}
		if len(request.GetAvatarData()) > int(images.MaxUploadSize) {
			return nil, status.Error(codes.ResourceExhausted, "размер изображения не должен превышать 10 МиБ")
		}

		filename, saveErr := s.storage.Save(bytes.NewReader(request.GetAvatarData()))
		if saveErr != nil {
			switch {
			case errors.Is(saveErr, images.ErrImageTooLarge):
				return nil, status.Error(codes.ResourceExhausted, "размер изображения не должен превышать 10 МиБ")
			case errors.Is(saveErr, images.ErrInvalidImage):
				return nil, status.Error(codes.InvalidArgument, "поддерживаются только изображения JPEG, PNG, GIF и WEBP")
			default:
				s.logger.ErrorContext(ctx, "failed to save avatar", "error", saveErr)
				return nil, status.Error(codes.Internal, "не удалось сохранить аватар")
			}
		}

		newFilename = filename
		update.AvatarURL = &filename
		update.AvatarURLSet = true
	}

	user, err := s.service.UpdateProfile(ctx, userID, update)
	if err != nil {
		if newFilename != "" && s.storage != nil {
			_ = s.storage.Delete(newFilename)
		}
		return nil, userError(err, "не удалось обновить профиль")
	}

	newAvatar := ""
	if user.AvatarURL != nil {
		newAvatar = *user.AvatarURL
	}
	if update.AvatarURLSet && previousAvatar != "" && previousAvatar != newAvatar && images.IsStoredFilename(previousAvatar) && s.storage != nil {
		if deleteErr := s.storage.Delete(previousAvatar); deleteErr != nil {
			s.logger.ErrorContext(ctx, "failed to delete old avatar", "filename", previousAvatar, "error", deleteErr)
		}
	}

	return s.userResponse(*user), nil
}

func (s *Server) DeleteMe(
	ctx context.Context,
	_ *userv1.DeleteMeRequest,
) (*emptypb.Empty, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}

	if err := s.service.DeleteProfile(ctx, userID); err != nil {
		return nil, userError(err, "не удалось удалить профиль")
	}

	if token := grpcmiddleware.AccessToken(ctx); token != "" {
		if revokeErr := s.tokens.Revoke(ctx, token); revokeErr != nil {
			s.logger.ErrorContext(ctx, "failed to revoke token after profile deletion", "error", revokeErr)
		}
	}

	return &emptypb.Empty{}, nil
}

func (s *Server) SearchUsers(
	ctx context.Context,
	request *userv1.SearchUsersRequest,
) (*userv1.SearchUsersResponse, error) {
	if _, err := grpcmiddleware.UserID(ctx, s.tokens, false, false); err != nil {
		return nil, err
	}
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "некорректные параметры поиска")
	}

	limit := int(request.GetLimit())
	if limit == 0 {
		limit = 20
	}
	users, err := s.search.SearchUsers(ctx, request.GetQuery(), limit, int(request.GetOffset()))
	if err != nil {
		return nil, userError(err, "не удалось выполнить поиск пользователей")
	}

	response := &userv1.SearchUsersResponse{Users: make([]*userv1.UserSearchItem, 0, len(users))}
	for _, user := range users {
		item := &userv1.UserSearchItem{
			UserId:  int32(user.ID),
			Name:    user.Name,
			UserTag: user.UserTag,
		}
		if user.Description != nil {
			description := *user.Description
			item.Description = &description
		}
		if user.AvatarURL != nil {
			avatarURL := images.PublicURL(s.baseURL, *user.AvatarURL)
			item.AvatarUrl = &avatarURL
		}
		response.Users = append(response.Users, item)
	}
	return response, nil
}

func (s *Server) Subscribe(
	ctx context.Context,
	request *userv1.SubscribeRequest,
) (*emptypb.Empty, error) {
	if request == nil || request.GetUserId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "некорректный идентификатор пользователя")
	}
	if err := s.changeSubscription(ctx, int(request.GetUserId()), true); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *Server) Unsubscribe(
	ctx context.Context,
	request *userv1.UnsubscribeRequest,
) (*emptypb.Empty, error) {
	if request == nil || request.GetUserId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "некорректный идентификатор пользователя")
	}
	if err := s.changeSubscription(ctx, int(request.GetUserId()), false); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *Server) changeSubscription(ctx context.Context, targetID int, subscribe bool) error {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return err
	}
	if subscribe {
		err = s.subscription.Subscribe(ctx, userID, targetID)
	} else {
		err = s.subscription.Unsubscribe(ctx, userID, targetID)
	}
	if err != nil {
		return userError(err, "не удалось изменить подписку")
	}
	return nil
}

func (s *Server) toUpdateInput(request *userv1.UpdateMeRequest) (domain.UpdateProfileInput, error) {
	input := domain.UpdateProfileInput{}

	if request.Name != nil {
		value := strings.TrimSpace(request.GetName())
		if value == "" || utf8.RuneCountInString(value) > 255 {
			return input, domain.ErrValidation
		}
		input.Name = &value
	}
	if request.UserTag != nil {
		value := strings.TrimSpace(request.GetUserTag())
		if value == "" || utf8.RuneCountInString(value) > 64 {
			return input, domain.ErrValidation
		}
		input.UserTag = &value
	}
	if request.ClearDescription && request.Description != nil {
		return input, domain.ErrValidation
	}
	if request.ClearDescription {
		input.DescriptionSet = true
	} else if request.Description != nil {
		value := strings.TrimSpace(request.GetDescription())
		if value == "" || utf8.RuneCountInString(value) > 5000 {
			return input, domain.ErrValidation
		}
		input.DescriptionSet = true
		input.Description = &value
	}
	if request.RemoveAvatar && len(request.GetAvatarData()) > 0 {
		return input, domain.ErrValidation
	}
	if request.RemoveAvatar {
		input.AvatarURLSet = true
	}
	if input.Name == nil && input.UserTag == nil && !input.DescriptionSet && !input.AvatarURLSet && len(request.GetAvatarData()) == 0 {
		return input, domain.ErrValidation
	}
	return input, nil
}

func (s *Server) userResponse(user domain.User) *userv1.UserProfileResponse {
	response := &userv1.UserProfileResponse{
		UserId:         int32(user.ID),
		Name:           user.Name,
		UserTag:        user.UserTag,
		BirthDate:      dateFromTime(user.BirthDate),
		CreatedAt:      timestamppb.New(user.CreatedAt),
		FollowersCount: user.FollowersCount,
	}
	if user.Description != nil {
		description := *user.Description
		response.Description = &description
	}
	if user.AvatarURL != nil {
		avatarURL := images.PublicURL(s.baseURL, *user.AvatarURL)
		response.AvatarUrl = &avatarURL
	}
	return response
}

func (s *Server) publicUserResponse(user domain.User) *userv1.PublicUserResponse {
	response := &userv1.PublicUserResponse{
		UserId:         int32(user.ID),
		Name:           user.Name,
		UserTag:        user.UserTag,
		CreatedAt:      timestamppb.New(user.CreatedAt),
		FollowersCount: user.FollowersCount,
		IsSubscribed:   user.IsSubscribed,
	}
	if user.Description != nil {
		description := *user.Description
		response.Description = &description
	}
	if user.AvatarURL != nil {
		avatarURL := images.PublicURL(s.baseURL, *user.AvatarURL)
		response.AvatarUrl = &avatarURL
	}
	return response
}

func userError(err error, fallback string) error {
	switch {
	case errors.Is(err, domain.ErrValidation):
		return status.Error(codes.InvalidArgument, fallback)
	case errors.Is(err, domain.ErrUserNotFound):
		return status.Error(codes.NotFound, "пользователь не найден")
	case errors.Is(err, domain.ErrUserTagExists):
		return grpcapi.NewConflictError("conflict", map[string]string{"user_tag": "already_exists"})
	case errors.Is(err, domain.ErrSubscriptionNotFound):
		return status.Error(codes.NotFound, "подписка не найдена")
	default:
		return status.Error(codes.Internal, fallback)
	}
}

func updateError(err error) error {
	if errors.Is(err, domain.ErrValidation) {
		return status.Error(codes.InvalidArgument, "некорректные данные профиля")
	}
	return status.Error(codes.Internal, "не удалось обновить профиль")
}
