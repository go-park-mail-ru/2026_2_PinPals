package grpc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"time"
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
	"google.golang.org/protobuf/types/known/structpb"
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

type userResponse struct {
	ID             int       `json:"user_id"`
	Name           string    `json:"name"`
	UserTag        string    `json:"user_tag"`
	BirthDate      time.Time `json:"birth_date"`
	Description    *string   `json:"description,omitempty"`
	AvatarURL      *string   `json:"avatar_url,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	FollowersCount int64     `json:"followers_count"`
}

type publicUserResponse struct {
	ID             int       `json:"user_id"`
	Name           string    `json:"name"`
	UserTag        string    `json:"user_tag"`
	Description    *string   `json:"description,omitempty"`
	AvatarURL      *string   `json:"avatar_url,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	FollowersCount int64     `json:"followers_count"`
	IsSubscribed   bool      `json:"is_subscribed"`
}

type userSearchItem struct {
	ID          int     `json:"user_id"`
	Name        string  `json:"name"`
	UserTag     string  `json:"user_tag"`
	Description *string `json:"description,omitempty"`
	AvatarURL   *string `json:"avatar_url,omitempty"`
}

type updateRequest struct {
	Name             *string         `json:"name"`
	UserTag          *string         `json:"user_tag"`
	Description      json.RawMessage `json:"description"`
	ClearDescription bool            `json:"clear_description,omitempty"`
	RemoveAvatar     bool            `json:"remove_avatar,omitempty"`
	FileData         string          `json:"file_data,omitempty"`
}

type searchRequest struct {
	Query  string `json:"q"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

func (s *Server) GetMe(
	ctx context.Context,
	_ *structpb.Struct,
) (*structpb.Struct, error) {
	userID, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		false,
		false,
	)
	if err != nil {
		return nil, err
	}

	user, err := s.service.GetProfile(ctx, userID)
	if err != nil {
		return nil, userError(
			err,
			"не удалось получить профиль",
		)
	}

	return grpcapi.Encode(s.userResponse(*user))
}

func (s *Server) GetUser(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input struct {
		UserID int `json:"user_id"`
	}

	if err := grpcapi.DecodeProto(request, &input); err != nil ||
		input.UserID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректный идентификатор пользователя",
		)
	}

	viewerID, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		true,
		false,
	)
	if err != nil {
		return nil, err
	}

	user, err := s.service.GetPublicProfile(
		ctx,
		input.UserID,
		viewerID,
	)
	if err != nil {
		return nil, userError(
			err,
			"не удалось получить профиль",
		)
	}

	return grpcapi.Encode(
		s.publicUserResponse(*user),
	)
}

func (s *Server) UpdateMe(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	userID, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		false,
		true,
	)
	if err != nil {
		return nil, err
	}

	var input updateRequest

	if err := grpcapi.DecodeProto(request, &input); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректные данные профиля",
		)
	}

	update, err := s.toUpdateInput(input)
	if err != nil {
		return nil, updateError(err)
	}

	current, err := s.service.GetProfile(ctx, userID)
	if err != nil {
		return nil, userError(
			err,
			"не удалось получить текущий профиль",
		)
	}

	previousAvatar := ""

	if current.AvatarURL != nil {
		previousAvatar = *current.AvatarURL
	}

	newFilename := ""

	if input.FileData != "" {
		if s.storage == nil {
			return nil, status.Error(
				codes.Internal,
				"загрузка аватара временно недоступна",
			)
		}

		fileData, decodeErr := base64.StdEncoding.DecodeString(
			input.FileData,
		)

		if decodeErr != nil {
			return nil, status.Error(
				codes.InvalidArgument,
				"некорректный файл аватара",
			)
		}

		if len(fileData) > int(images.MaxUploadSize) {
			return nil, status.Error(
				codes.ResourceExhausted,
				"размер изображения не должен превышать 10 МиБ",
			)
		}

		filename, saveErr := s.storage.Save(
			bytes.NewReader(fileData),
		)

		if saveErr != nil {
			switch {
			case errors.Is(saveErr, images.ErrImageTooLarge):
				return nil, status.Error(
					codes.ResourceExhausted,
					"размер изображения не должен превышать 10 МиБ",
				)

			case errors.Is(saveErr, images.ErrInvalidImage):
				return nil, status.Error(
					codes.InvalidArgument,
					"поддерживаются только изображения JPEG, PNG, GIF и WEBP",
				)

			default:
				s.logger.ErrorContext(
					ctx,
					"failed to save avatar",
					"error",
					saveErr,
				)

				return nil, status.Error(
					codes.Internal,
					"не удалось сохранить аватар",
				)
			}
		}

		newFilename = filename
		update.AvatarURL = &filename
		update.AvatarURLSet = true
	}

	user, err := s.service.UpdateProfile(
		ctx,
		userID,
		update,
	)

	if err != nil {
		if newFilename != "" && s.storage != nil {
			_ = s.storage.Delete(newFilename)
		}

		return nil, userError(
			err,
			"не удалось обновить профиль",
		)
	}

	newAvatar := ""

	if user.AvatarURL != nil {
		newAvatar = *user.AvatarURL
	}

	if update.AvatarURLSet &&
		previousAvatar != "" &&
		previousAvatar != newAvatar &&
		images.IsStoredFilename(previousAvatar) &&
		s.storage != nil {

		if deleteErr := s.storage.Delete(previousAvatar); deleteErr != nil {
			s.logger.ErrorContext(
				ctx,
				"failed to delete old avatar",
				"filename",
				previousAvatar,
				"error",
				deleteErr,
			)
		}
	}

	return grpcapi.Encode(
		s.userResponse(*user),
	)
}

func (s *Server) DeleteMe(
	ctx context.Context,
	_ *structpb.Struct,
) (*structpb.Struct, error) {
	userID, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		false,
		true,
	)
	if err != nil {
		return nil, err
	}

	if err := s.service.DeleteProfile(ctx, userID); err != nil {
		return nil, userError(
			err,
			"не удалось удалить профиль",
		)
	}

	if token := grpcmiddleware.AccessToken(ctx); token != "" {
		if revokeErr := s.tokens.Revoke(ctx, token); revokeErr != nil {
			s.logger.ErrorContext(
				ctx,
				"failed to revoke token after profile deletion",
				"error",
				revokeErr,
			)
		}
	}

	return grpcapi.Encode(
		map[string]any{"ok": true},
	)
}

func (s *Server) SearchUsers(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	if _, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		false,
		false,
	); err != nil {
		return nil, err
	}

	var input searchRequest

	if err := grpcapi.DecodeProto(request, &input); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректные параметры поиска",
		)
	}

	if input.Limit == 0 {
		input.Limit = 20
	}

	users, err := s.search.SearchUsers(
		ctx,
		input.Query,
		input.Limit,
		input.Offset,
	)
	if err != nil {
		return nil, userError(
			err,
			"не удалось выполнить поиск пользователей",
		)
	}

	result := struct {
		Users []userSearchItem `json:"users"`
	}{
		Users: make([]userSearchItem, len(users)),
	}

	for i, user := range users {
		avatarURL := user.AvatarURL

		if avatarURL != nil {
			publicURL := images.PublicURL(
				s.baseURL,
				*avatarURL,
			)

			avatarURL = &publicURL
		}

		result.Users[i] = userSearchItem{
			ID:          user.ID,
			Name:        user.Name,
			UserTag:     user.UserTag,
			Description: user.Description,
			AvatarURL:   avatarURL,
		}
	}

	return grpcapi.Encode(result)
}

func (s *Server) Subscribe(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	return s.changeSubscription(ctx, request, true)
}

func (s *Server) Unsubscribe(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	return s.changeSubscription(ctx, request, false)
}

func (s *Server) changeSubscription(
	ctx context.Context,
	request *structpb.Struct,
	subscribe bool,
) (*structpb.Struct, error) {
	userID, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		false,
		true,
	)
	if err != nil {
		return nil, err
	}

	var input struct {
		UserID int `json:"user_id"`
	}

	if err := grpcapi.DecodeProto(request, &input); err != nil ||
		input.UserID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректный идентификатор пользователя",
		)
	}

	if subscribe {
		err = s.subscription.Subscribe(
			ctx,
			userID,
			input.UserID,
		)
	} else {
		err = s.subscription.Unsubscribe(
			ctx,
			userID,
			input.UserID,
		)
	}

	if err != nil {
		return nil, userError(
			err,
			"не удалось изменить подписку",
		)
	}

	return grpcapi.Encode(
		map[string]any{"ok": true},
	)
}

func (s *Server) toUpdateInput(
	request updateRequest,
) (domain.UpdateProfileInput, error) {
	input := domain.UpdateProfileInput{
		Name:    trimPointer(request.Name),
		UserTag: trimPointer(request.UserTag),
	}

	if request.ClearDescription {
		if len(request.Description) > 0 {
			return input, domain.ErrValidation
		}

		input.DescriptionSet = true
	} else if len(request.Description) > 0 {
		input.DescriptionSet = true

		raw := request.Description

		if string(raw) == "null" {
			input.Description = nil
		} else {
			var description string

			if err := json.Unmarshal(raw, &description); err != nil {
				return input, domain.ErrValidation
			}

			description = strings.TrimSpace(description)

			if utf8.RuneCountInString(description) > 5000 {
				return input, domain.ErrValidation
			}

			input.Description = &description
		}
	}

	if request.Name != nil {
		value := strings.TrimSpace(*request.Name)

		if value == "" || utf8.RuneCountInString(value) > 255 {
			return input, domain.ErrValidation
		}

		input.Name = &value
	}

	if request.UserTag != nil {
		value := strings.TrimSpace(*request.UserTag)

		if value == "" || utf8.RuneCountInString(value) > 64 {
			return input, domain.ErrValidation
		}

		input.UserTag = &value
	}

	if request.RemoveAvatar && request.FileData != "" {
		return input, domain.ErrValidation
	}

	if request.RemoveAvatar {
		input.AvatarURLSet = true
	}

	if input.Name == nil &&
		input.UserTag == nil &&
		!input.DescriptionSet &&
		!input.AvatarURLSet &&
		request.FileData == "" {
		return input, domain.ErrValidation
	}

	return input, nil
}

func (s *Server) userResponse(user domain.User) userResponse {
	avatarURL := user.AvatarURL

	if avatarURL != nil {
		publicURL := images.PublicURL(
			s.baseURL,
			*avatarURL,
		)

		avatarURL = &publicURL
	}

	return userResponse{
		ID:             user.ID,
		Name:           user.Name,
		UserTag:        user.UserTag,
		BirthDate:      user.BirthDate,
		Description:    user.Description,
		AvatarURL:      avatarURL,
		CreatedAt:      user.CreatedAt,
		FollowersCount: user.FollowersCount,
	}
}

func (s *Server) publicUserResponse(user domain.User) publicUserResponse {
	avatarURL := user.AvatarURL

	if avatarURL != nil {
		publicURL := images.PublicURL(
			s.baseURL,
			*avatarURL,
		)

		avatarURL = &publicURL
	}

	return publicUserResponse{
		ID:             user.ID,
		Name:           user.Name,
		UserTag:        user.UserTag,
		Description:    user.Description,
		AvatarURL:      avatarURL,
		CreatedAt:      user.CreatedAt,
		FollowersCount: user.FollowersCount,
		IsSubscribed:   user.IsSubscribed,
	}
}

func trimPointer(value *string) *string {
	if value == nil {
		return nil
	}

	trimmed := strings.TrimSpace(*value)
	return &trimmed
}

func userError(err error, fallback string) error {
	switch {
	case errors.Is(err, domain.ErrValidation):
		return status.Error(codes.InvalidArgument, fallback)

	case errors.Is(err, domain.ErrUserNotFound):
		return status.Error(codes.NotFound, "пользователь не найден")

	case errors.Is(err, domain.ErrUserTagExists):
		return grpcapi.NewConflictError(
			"conflict",
			map[string]string{
				"user_tag": "already_exists",
			},
		)

	case errors.Is(err, domain.ErrSubscriptionNotFound):
		return status.Error(
			codes.NotFound,
			"подписка не найдена",
		)

	default:
		return status.Error(codes.Internal, fallback)
	}
}

func updateError(err error) error {
	if errors.Is(err, domain.ErrValidation) {
		return status.Error(
			codes.InvalidArgument,
			"некорректные данные профиля",
		)
	}

	return status.Error(
		codes.Internal,
		"не удалось обновить профиль",
	)
}
