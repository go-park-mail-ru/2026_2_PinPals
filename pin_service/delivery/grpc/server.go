package grpc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	pinv1 "2026_2_PinPals/gen/pin/v1"
	"2026_2_PinPals/pin_service/domain"
	"2026_2_PinPals/pin_service/usecase"
	"2026_2_PinPals/pkg/grpcapi"
	"2026_2_PinPals/pkg/grpcmiddleware"
	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type Server struct {
	pinv1.UnimplementedPinServiceServer

	pins     *usecase.Service
	desks    *usecase.DeskService
	likes    *usecase.LikeService
	search   *usecase.SearchService
	tokens   *middleware.TokenManager
	storage  *images.Storage
	imageDir string
	baseURL  string
	logger   *slog.Logger
}

func NewServer(
	pins *usecase.Service,
	desks *usecase.DeskService,
	likes *usecase.LikeService,
	search *usecase.SearchService,
	tokens *middleware.TokenManager,
	storage *images.Storage,
	imageDir string,
	baseURL string,
	logger *slog.Logger,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}

	return &Server{
		pins:     pins,
		desks:    desks,
		likes:    likes,
		search:   search,
		tokens:   tokens,
		storage:  storage,
		imageDir: imageDir,
		baseURL:  strings.TrimRight(baseURL, "/"),
		logger:   logger,
	}
}

type pinResponse struct {
	ID          int             `json:"pin_id"`
	CreatorID   int             `json:"creator_id"`
	ImageURL    string          `json:"image_url"`
	Name        string          `json:"name"`
	Description *string         `json:"description,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	Author      *authorResponse `json:"author,omitempty"`
}

type authorResponse struct {
	ID             int     `json:"user_id"`
	Name           string  `json:"name"`
	UserTag        string  `json:"user_tag"`
	AvatarURL      *string `json:"avatar_url,omitempty"`
	FollowersCount int64   `json:"followers_count"`
	IsSubscribed   bool    `json:"is_subscribed"`
}

type cursorResponse struct {
	CreatedAt time.Time `json:"created_at"`
	ID        int       `json:"id"`
}

type deskResponse struct {
	ID           int           `json:"desk_id"`
	CreatorID    int           `json:"creator_id"`
	Name         string        `json:"name"`
	Description  *string       `json:"description,omitempty"`
	AvatarImgURL *string       `json:"avatar_img_url,omitempty"`
	EntryStatus  int16         `json:"entry_status"`
	CreatedAt    time.Time     `json:"created_at"`
	Pins         []pinResponse `json:"pins,omitempty"`
}

type pinListResponse struct {
	Pins       []pinResponse   `json:"pins"`
	NextCursor *cursorResponse `json:"next_cursor,omitempty"`
}

type pinSearchResponse struct {
	Pins []pinResponse `json:"pins"`
}

type deskListResponse struct {
	Desks []deskResponse `json:"desks"`
}

type deskPreviewResponse struct {
	Pins []pinResponse `json:"pins"`
}

type listPinsRequest struct {
	Limit  *int `json:"limit"`
	Cursor *struct {
		CreatedAt time.Time `json:"created_at"`
		ID        int       `json:"id"`
	} `json:"cursor"`
}

func validateListPinsRequest(input listPinsRequest) error {
	if input.Limit != nil {
		if *input.Limit < 1 || *input.Limit > 100 {
			return status.Error(
				codes.InvalidArgument,
				"invalid pagination",
			)
		}
	}

	if input.Cursor != nil {
		if input.Cursor.CreatedAt.IsZero() || input.Cursor.ID < 1 {
			return status.Error(
				codes.InvalidArgument,
				"invalid pagination",
			)
		}
	}

	return nil
}

type createPinRequest struct {
	Name        string   `json:"name"`
	Description *string  `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	FileData    string   `json:"file_data"`
}

type updatePinRequest struct {
	Name        *string         `json:"name,omitempty"`
	Description json.RawMessage `json:"description,omitempty"`
}

type searchRequest struct {
	Query  string `json:"q"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

type createDeskRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	EntryStatus int16   `json:"entry_status"`
	FileData    string  `json:"file_data,omitempty"`
}

type updateDeskRequest struct {
	Name         *string         `json:"name,omitempty"`
	Description  json.RawMessage `json:"description,omitempty"`
	EntryStatus  *int16          `json:"entry_status,omitempty"`
	RemoveAvatar bool            `json:"remove_avatar,omitempty"`
	FileData     string          `json:"file_data,omitempty"`
}

func (s *Server) ListPins(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input listPinsRequest

	if err := grpcapi.Decode(request, &input); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid pagination",
		)
	}

	if err := validateListPinsRequest(input); err != nil {
		return nil, err
	}

	limit := 20

	if input.Limit != nil {
		limit = *input.Limit
	}

	var cursor *domain.Cursor

	if input.Cursor != nil {
		cursor = &domain.Cursor{
			CreatedAt: input.Cursor.CreatedAt,
			ID:        input.Cursor.ID,
		}
	}

	page, err := s.pins.List(ctx, limit, cursor)
	if err != nil {
		return nil, pinError(err, "failed to get pins")
	}

	return grpcapi.Encode(s.pinListResponse(page))
}

func (s *Server) GetPin(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input struct {
		PinID int `json:"pin_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.PinID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid pin id",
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

	pin, err := s.pins.GetByID(
		ctx,
		input.PinID,
		viewerID,
	)
	if err != nil {
		return nil, pinError(err, "failed to get pin")
	}

	return grpcapi.Encode(
		s.pinWithAuthorResponse(pin),
	)
}

func (s *Server) CreatePin(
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

	var input createPinRequest

	if err := grpcapi.Decode(request, &input); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid pin data",
		)
	}

	if s.storage == nil {
		return nil, status.Error(
			codes.Internal,
			"image storage is not configured",
		)
	}

	if strings.TrimSpace(input.Name) == "" ||
		utf8.RuneCountInString(strings.TrimSpace(input.Name)) > 255 ||
		input.FileData == "" {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid pin data",
		)
	}

	imageData, err := base64.StdEncoding.DecodeString(
		input.FileData,
	)
	if err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid image data",
		)
	}

	if len(imageData) > int(images.MaxUploadSize) {
		return nil, status.Error(
			codes.ResourceExhausted,
			"request body too large",
		)
	}

	filename, err := s.storage.Save(
		bytes.NewReader(imageData),
	)
	if err != nil {
		if errors.Is(err, images.ErrImageTooLarge) {
			return nil, status.Error(
				codes.ResourceExhausted,
				"изображение превышает 10 МиБ",
			)
		}

		if errors.Is(err, images.ErrInvalidImage) {
			return nil, status.Error(
				codes.InvalidArgument,
				"недопустимый формат изображения",
			)
		}

		s.logger.ErrorContext(
			ctx,
			"failed to store pin image",
			"error",
			err,
		)

		return nil, status.Error(
			codes.Internal,
			"не удалось сохранить изображение",
		)
	}

	pin, err := s.pins.Create(
		ctx,
		userID,
		domain.CreatePinInput{
			ImageURL:    filename,
			Name:        input.Name,
			Description: input.Description,
			Tags:        input.Tags,
		},
	)

	if err != nil {
		_ = s.storage.Delete(filename)
		return nil, pinError(err, "failed to create pin")
	}

	return grpcapi.Encode(s.pinResponse(pin))
}

func (s *Server) UpdatePin(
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

	var input struct {
		PinID       int             `json:"pin_id"`
		Name        *string         `json:"name"`
		Description json.RawMessage `json:"description"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.PinID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid pin id",
		)
	}

	updateRequest := updatePinRequest{
		Name:        input.Name,
		Description: input.Description,
	}

	update, descriptionSet, err := updateRequest.toDomain()
	if err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid pin data",
		)
	}

	pin, err := s.pins.Update(
		ctx,
		userID,
		input.PinID,
		update,
		descriptionSet,
	)
	if err != nil {
		return nil, pinError(err, "update pin")
	}

	return grpcapi.Encode(s.pinResponse(pin))
}

func (s *Server) DeletePin(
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

	var input struct {
		PinID int `json:"pin_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.PinID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid pin id",
		)
	}

	pin, err := s.pins.Delete(
		ctx,
		userID,
		input.PinID,
	)
	if err != nil {
		return nil, pinError(err, "delete pin")
	}

	if s.storage != nil &&
		images.IsStoredFilename(pin.ImageURL) {
		if err := s.storage.Delete(pin.ImageURL); err != nil {
			s.logger.ErrorContext(
				ctx,
				"failed to delete pin image",
				"pin_id",
				input.PinID,
				"error",
				err,
			)
		}
	}

	return grpcapi.Encode(
		map[string]any{"ok": true},
	)
}

func (s *Server) SearchPins(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input searchRequest

	if err := grpcapi.Decode(request, &input); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid search parameters",
		)
	}

	if input.Limit == 0 {
		input.Limit = 20
	}

	pins, err := s.search.SearchPins(
		ctx,
		input.Query,
		input.Limit,
		input.Offset,
	)
	if err != nil {
		return nil, pinError(
			err,
			"invalid search parameters",
		)
	}

	result := pinSearchResponse{
		Pins: make([]pinResponse, len(pins)),
	}

	for i, pin := range pins {
		result.Pins[i] = s.pinResponse(pin)
	}

	return grpcapi.Encode(result)
}

func (s *Server) SearchDesks(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input searchRequest

	if err := grpcapi.Decode(request, &input); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid search parameters",
		)
	}

	if input.Limit == 0 {
		input.Limit = 20
	}

	visitorID, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		true,
		false,
	)
	if err != nil {
		return nil, err
	}

	desks, err := s.search.SearchDesks(
		ctx,
		input.Query,
		input.Limit,
		input.Offset,
		visitorID,
	)
	if err != nil {
		return nil, pinError(
			err,
			"invalid search parameters",
		)
	}

	return grpcapi.Encode(
		s.deskListResponse(desks),
	)
}

func (s *Server) CreateDesk(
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

	var input createDeskRequest

	if err := grpcapi.Decode(request, &input); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"Некорректные данные доски",
		)
	}

	if utf8.RuneCountInString(input.Name) > 255 ||
		input.EntryStatus < 0 ||
		input.EntryStatus > 2 ||
		(input.Description != nil &&
			utf8.RuneCountInString(*input.Description) > 2000) {
		return nil, status.Error(
			codes.InvalidArgument,
			"Некорректные данные доски",
		)
	}

	var avatar io.Reader

	if input.FileData != "" {
		avatarData, err := base64.StdEncoding.DecodeString(
			input.FileData,
		)
		if err != nil {
			return nil, status.Error(
				codes.InvalidArgument,
				"Некорректный файл аватара",
			)
		}

		if len(avatarData) > int(images.MaxUploadSize) {
			return nil, status.Error(
				codes.ResourceExhausted,
				"Размер изображения не должен превышать 10 МиБ",
			)
		}

		avatar = bytes.NewReader(avatarData)
	}

	desk, err := s.desks.Create(
		ctx,
		userID,
		domain.CreateDeskInput{
			Name:        input.Name,
			Description: input.Description,
			EntryStatus: input.EntryStatus,
			Avatar:      avatar,
		},
	)
	if err != nil {
		return nil, pinError(
			err,
			"Не удалось создать доску",
		)
	}

	return grpcapi.Encode(
		s.deskResponse(desk, nil),
	)
}

func (s *Server) ListOwnDesks(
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

	desks, err := s.desks.ListOwn(ctx, userID)
	if err != nil {
		return nil, pinError(
			err,
			"Не удалось получить доски",
		)
	}

	return grpcapi.Encode(
		s.deskListResponse(desks),
	)
}

func (s *Server) ListPublicDesks(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input struct {
		UserID int `json:"user_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.UserID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"Некорректный идентификатор пользователя",
		)
	}

	visitorID, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		true,
		false,
	)
	if err != nil {
		return nil, err
	}

	desks, err := s.desks.ListPublic(
		ctx,
		input.UserID,
		visitorID,
		100,
	)
	if err != nil {
		return nil, pinError(
			err,
			"Не удалось получить доски",
		)
	}

	return grpcapi.Encode(
		s.deskListResponse(desks),
	)
}

func (s *Server) GetDesk(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input struct {
		DeskID int `json:"desk_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.DeskID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"Некорректный идентификатор доски",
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

	result, err := s.desks.GetWithPins(
		ctx,
		viewerID,
		input.DeskID,
	)
	if err != nil {
		return nil, pinError(
			err,
			"Не удалось получить доску",
		)
	}

	return grpcapi.Encode(
		s.deskResponse(result.Desk, result.Pins),
	)
}

func (s *Server) GetDeskPreview(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input struct {
		DeskID int `json:"desk_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.DeskID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"Некорректный идентификатор доски",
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

	pins, err := s.desks.GetFirstPins(
		ctx,
		viewerID,
		input.DeskID,
	)
	if err != nil {
		return nil, pinError(
			err,
			"Не удалось получить превью доски",
		)
	}

	result := deskPreviewResponse{
		Pins: make([]pinResponse, len(pins)),
	}

	for i, pin := range pins {
		result.Pins[i] = s.pinResponse(pin)
	}

	return grpcapi.Encode(result)
}

func (s *Server) UpdateDesk(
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

	var input struct {
		DeskID       int             `json:"desk_id"`
		Name         *string         `json:"name"`
		Description  json.RawMessage `json:"description"`
		EntryStatus  *int16          `json:"entry_status"`
		RemoveAvatar bool            `json:"remove_avatar"`
		FileData     string          `json:"file_data"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.DeskID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"Некорректный идентификатор доски",
		)
	}

	updateRequest := updateDeskRequest{
		Name:         input.Name,
		Description:  input.Description,
		EntryStatus:  input.EntryStatus,
		RemoveAvatar: input.RemoveAvatar,
		FileData:     input.FileData,
	}

	update, avatarData, err := updateRequest.toDomain()
	if err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"Некорректные данные доски",
		)
	}

	if len(avatarData) > 0 {
		update.Avatar = bytes.NewReader(avatarData)
	}

	desk, err := s.desks.Update(
		ctx,
		userID,
		input.DeskID,
		update,
	)
	if err != nil {
		return nil, pinError(
			err,
			"Не удалось изменить доску",
		)
	}

	return grpcapi.Encode(
		s.deskResponse(desk, nil),
	)
}

func (s *Server) DeleteDesk(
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

	var input struct {
		DeskID int `json:"desk_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.DeskID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"Некорректный идентификатор доски",
		)
	}

	if err := s.desks.Delete(
		ctx,
		userID,
		input.DeskID,
	); err != nil {
		return nil, pinError(
			err,
			"Не удалось удалить доску",
		)
	}

	return grpcapi.Encode(
		map[string]any{"ok": true},
	)
}

func (s *Server) AddPinToDesk(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	return s.changeDeskPin(ctx, request, true)
}

func (s *Server) RemovePinFromDesk(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	return s.changeDeskPin(ctx, request, false)
}

func (s *Server) changeDeskPin(
	ctx context.Context,
	request *structpb.Struct,
	add bool,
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
		DeskID int `json:"desk_id"`
		PinID  int `json:"pin_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.DeskID < 1 ||
		input.PinID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"Некорректные идентификаторы доски и пина",
		)
	}

	if add {
		err = s.desks.AddPin(
			ctx,
			userID,
			input.DeskID,
			input.PinID,
		)
	} else {
		err = s.desks.RemovePin(
			ctx,
			userID,
			input.DeskID,
			input.PinID,
		)
	}

	if err != nil {
		return nil, pinError(
			err,
			"Не удалось изменить состав доски",
		)
	}

	return grpcapi.Encode(
		map[string]any{"ok": true},
	)
}

func (s *Server) AddLike(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	return s.changeLike(ctx, request, true)
}

func (s *Server) RemoveLike(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	return s.changeLike(ctx, request, false)
}

func (s *Server) changeLike(
	ctx context.Context,
	request *structpb.Struct,
	add bool,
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
		PinID int `json:"pin_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.PinID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid pin id",
		)
	}

	if add {
		err = s.likes.Add(
			ctx,
			userID,
			input.PinID,
		)
	} else {
		err = s.likes.Remove(
			ctx,
			userID,
			input.PinID,
		)
	}

	if err != nil {
		return nil, pinError(
			err,
			"pin like request failed",
		)
	}

	stats, err := s.likes.Stats(
		ctx,
		userID,
		input.PinID,
	)
	if err != nil {
		return nil, pinError(
			err,
			"pin like request failed",
		)
	}

	return grpcapi.Encode(stats)
}

func (s *Server) GetLikeStats(
	ctx context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	var input struct {
		PinID int `json:"pin_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.PinID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid pin id",
		)
	}

	userID, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		true,
		false,
	)
	if err != nil {
		return nil, err
	}

	stats, err := s.likes.Stats(
		ctx,
		userID,
		input.PinID,
	)
	if err != nil {
		return nil, pinError(
			err,
			"pin like request failed",
		)
	}

	return grpcapi.Encode(stats)
}

func (s *Server) GetImage(
	_ context.Context,
	request *structpb.Struct,
) (*structpb.Struct, error) {
	filename := grpcapi.String(request, "filename")

	if !validImageFilename(filename) {
		return nil, status.Error(
			codes.InvalidArgument,
			"Некорректное имя файла изображения",
		)
	}

	path := filepath.Join(
		s.imageDir,
		filename,
	)

	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, status.Error(
				codes.NotFound,
				"изображение не найдено",
			)
		}

		return nil, status.Error(
			codes.Internal,
			"Не удалось прочитать изображение",
		)
	}

	if info.IsDir() {
		return nil, status.Error(
			codes.NotFound,
			"изображение не найдено",
		)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, status.Error(
				codes.NotFound,
				"изображение не найдено",
			)
		}

		return nil, status.Error(
			codes.Internal,
			"Не удалось прочитать изображение",
		)
	}

	contentType := mime.TypeByExtension(
		strings.ToLower(filepath.Ext(filename)),
	)

	if contentType == "" {
		contentType = "application/octet-stream"
	}

	return grpcapi.Encode(
		map[string]any{
			"file_data":    base64.StdEncoding.EncodeToString(content),
			"content_type": contentType,
			"modified_at": info.ModTime().UTC().Format(
				time.RFC3339Nano,
			),
		},
	)
}

func (r updatePinRequest) toDomain() (
	domain.UpdatePinInput,
	bool,
	error,
) {
	input := domain.UpdatePinInput{
		Name: r.Name,
	}

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)

		if name == "" || utf8.RuneCountInString(name) > 255 {
			return input, false, domain.ErrValidation
		}

		input.Name = &name
	}

	descriptionSet := len(r.Description) > 0

	if descriptionSet {
		if string(r.Description) == "null" {
			input.Description = nil
		} else {
			var description string

			if err := json.Unmarshal(
				r.Description,
				&description,
			); err != nil {
				return input, false, domain.ErrValidation
			}

			description = strings.TrimSpace(description)

			if utf8.RuneCountInString(description) > 2000 {
				return input, false, domain.ErrValidation
			}

			input.Description = &description
		}
	}

	if input.Name == nil && !descriptionSet {
		return input, false, domain.ErrValidation
	}

	return input, descriptionSet, nil
}

func (r updateDeskRequest) toDomain() (
	domain.UpdateDeskInput,
	[]byte,
	error,
) {
	input := domain.UpdateDeskInput{
		Name:        trimString(r.Name),
		EntryStatus: r.EntryStatus,
	}

	if r.Name != nil {
		name := strings.TrimSpace(*r.Name)

		if name == "" || utf8.RuneCountInString(name) > 255 {
			return input, nil, domain.ErrValidation
		}

		input.Name = &name
	}

	if len(r.Description) > 0 {
		input.DescriptionSet = true

		if string(r.Description) != "null" {
			var description string

			if err := json.Unmarshal(
				r.Description,
				&description,
			); err != nil {
				return input, nil, domain.ErrValidation
			}

			description = strings.TrimSpace(description)

			if utf8.RuneCountInString(description) > 2000 {
				return input, nil, domain.ErrValidation
			}

			input.Description = &description
		}
	}

	if r.EntryStatus != nil &&
		(*r.EntryStatus < 0 || *r.EntryStatus > 2) {
		return input, nil, domain.ErrValidation
	}

	if r.RemoveAvatar && r.FileData != "" {
		return input, nil, domain.ErrValidation
	}

	if r.RemoveAvatar {
		input.AvatarImgURLSet = true
	}

	if input.Name == nil &&
		input.EntryStatus == nil &&
		!input.DescriptionSet &&
		!input.AvatarImgURLSet &&
		r.FileData == "" {
		return input, nil, domain.ErrValidation
	}

	var avatar []byte

	if r.FileData != "" {
		decoded, err := base64.StdEncoding.DecodeString(
			r.FileData,
		)
		if err != nil {
			return input, nil, domain.ErrValidation
		}

		if len(decoded) > int(images.MaxUploadSize) {
			return input, nil, domain.ErrImageTooLarge
		}

		avatar = decoded
	}

	return input, avatar, nil
}

func (s *Server) pinResponse(pin domain.Pin) pinResponse {
	imageURL := images.PublicURL(
		s.baseURL,
		pin.ImageURL,
	)

	return pinResponse{
		ID:          pin.ID,
		CreatorID:   pin.CreatorID,
		ImageURL:    imageURL,
		Name:        pin.Name,
		Description: pin.Description,
		CreatedAt:   pin.CreatedAt,
	}
}

func (s *Server) pinWithAuthorResponse(
	pin domain.PinWithAuthor,
) pinResponse {
	response := s.pinResponse(pin.Pin)

	if pin.Author.ID < 1 {
		return response
	}

	avatarURL := pin.Author.AvatarURL

	if avatarURL != nil {
		publicURL := images.PublicURL(
			s.baseURL,
			*avatarURL,
		)

		avatarURL = &publicURL
	}

	response.Author = &authorResponse{
		ID:             pin.Author.ID,
		Name:           pin.Author.Name,
		UserTag:        pin.Author.UserTag,
		AvatarURL:      avatarURL,
		FollowersCount: pin.Author.FollowersCount,
		IsSubscribed:   pin.Author.IsSubscribed,
	}

	return response
}

func (s *Server) pinListResponse(page domain.Page) pinListResponse {
	result := pinListResponse{
		Pins: make([]pinResponse, len(page.Pins)),
	}

	for i, pin := range page.Pins {
		result.Pins[i] = s.pinResponse(pin)
	}

	if page.NextCursor != nil {
		result.NextCursor = &cursorResponse{
			CreatedAt: page.NextCursor.CreatedAt,
			ID:        page.NextCursor.ID,
		}
	}

	return result
}

func (s *Server) deskResponse(
	desk domain.Desk,
	pins []domain.Pin,
) deskResponse {
	avatarURL := desk.AvatarImgURL

	if avatarURL != nil {
		publicURL := images.PublicURL(
			s.baseURL,
			*avatarURL,
		)

		avatarURL = &publicURL
	}

	result := deskResponse{
		ID:           desk.ID,
		CreatorID:    desk.CreatorID,
		Name:         desk.Name,
		Description:  desk.Description,
		AvatarImgURL: avatarURL,
		EntryStatus:  desk.EntryStatus,
		CreatedAt:    desk.CreatedAt,
	}

	if pins != nil {
		result.Pins = make([]pinResponse, len(pins))

		for i, pin := range pins {
			result.Pins[i] = s.pinResponse(pin)
		}
	}

	return result
}

func (s *Server) deskListResponse(
	desks []domain.Desk,
) deskListResponse {
	result := deskListResponse{
		Desks: make([]deskResponse, len(desks)),
	}

	for i, desk := range desks {
		result.Desks[i] = s.deskResponse(desk, nil)
	}

	return result
}

func trimString(value *string) *string {
	if value == nil {
		return nil
	}

	v := strings.TrimSpace(*value)
	return &v
}

func validImageFilename(filename string) bool {
	if filename == "" ||
		filepath.Base(filename) != filename ||
		strings.ContainsAny(filename, `/\`) {
		return false
	}

	switch strings.ToLower(filepath.Ext(filename)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true

	default:
		return false
	}
}

func pinError(err error, fallback string) error {
	switch {
	case errors.Is(err, domain.ErrValidation):
		return status.Error(
			codes.InvalidArgument,
			fallback,
		)

	case errors.Is(err, domain.ErrPinNotFound),
		errors.Is(err, domain.ErrDeskNotFound):
		return status.Error(
			codes.NotFound,
			fallback,
		)

	case errors.Is(err, domain.ErrDeskForbidden),
		errors.Is(err, domain.ErrPinForbidden):
		return status.Error(
			codes.PermissionDenied,
			fallback,
		)

	case errors.Is(err, domain.ErrImageTooLarge):
		return status.Error(
			codes.ResourceExhausted,
			"Размер изображения не должен превышать 10 МиБ",
		)

	case errors.Is(err, domain.ErrInvalidImage):
		return status.Error(
			codes.InvalidArgument,
			"Поддерживаются только изображения JPEG, PNG, GIF и WEBP",
		)

	default:
		return status.Error(
			codes.Internal,
			fallback,
		)
	}
}
