package grpc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	pinv1 "2026_2_PinPals/gen/pin/v1"
	"2026_2_PinPals/pin_service/domain"
	"2026_2_PinPals/pin_service/usecase"
	"2026_2_PinPals/pkg/grpcmiddleware"
	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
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

func (s *Server) ListPins(
	ctx context.Context,
	request *pinv1.ListPinsRequest,
) (*pinv1.PinListResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid pagination")
	}
	limit := 20
	if request.Limit != nil {
		limit = int(request.GetLimit())
		if limit < 1 || limit > 100 {
			return nil, status.Error(codes.InvalidArgument, "invalid pagination")
		}
	}

	var cursor *domain.Cursor
	if request.Cursor != nil {
		if request.Cursor.CreatedAt == nil || request.Cursor.CreatedAt.CheckValid() != nil || request.Cursor.GetId() < 1 {
			return nil, status.Error(codes.InvalidArgument, "invalid pagination")
		}
		cursor = &domain.Cursor{CreatedAt: request.Cursor.CreatedAt.AsTime(), ID: int(request.Cursor.GetId())}
	}

	page, err := s.pins.List(ctx, limit, cursor)
	if err != nil {
		return nil, pinError(err, "failed to get pins")
	}
	return s.pinListResponse(page), nil
}

func (s *Server) GetPin(
	ctx context.Context,
	request *pinv1.GetPinRequest,
) (*pinv1.PinResponse, error) {
	if request == nil || request.GetPinId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "invalid pin id")
	}
	viewerID, err := grpcmiddleware.UserID(ctx, s.tokens, true, false)
	if err != nil {
		return nil, err
	}
	pin, err := s.pins.GetByID(ctx, int(request.GetPinId()), viewerID)
	if err != nil {
		return nil, pinError(err, "failed to get pin")
	}
	return s.pinWithAuthorResponse(pin), nil
}

func (s *Server) CreatePin(
	ctx context.Context,
	request *pinv1.CreatePinRequest,
) (*pinv1.PinResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if request == nil || strings.TrimSpace(request.GetName()) == "" || utf8.RuneCountInString(strings.TrimSpace(request.GetName())) > 255 || len(request.GetImageData()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid pin data")
	}
	if s.storage == nil {
		return nil, status.Error(codes.Internal, "image storage is not configured")
	}
	if len(request.GetImageData()) > int(images.MaxUploadSize) {
		return nil, status.Error(codes.ResourceExhausted, "request body too large")
	}

	filename, err := s.storage.Save(bytes.NewReader(request.GetImageData()))
	if err != nil {
		if errors.Is(err, images.ErrImageTooLarge) {
			return nil, status.Error(codes.ResourceExhausted, "изображение превышает 10 МиБ")
		}
		if errors.Is(err, images.ErrInvalidImage) {
			return nil, status.Error(codes.InvalidArgument, "недопустимый формат изображения")
		}
		s.logger.ErrorContext(ctx, "failed to store pin image", "error", err)
		return nil, status.Error(codes.Internal, "не удалось сохранить изображение")
	}

	var description *string
	if request.Description != nil {
		value := request.GetDescription()
		description = &value
	}
	pin, err := s.pins.Create(ctx, userID, domain.CreatePinInput{
		ImageURL:    filename,
		Name:        request.GetName(),
		Description: description,
		Tags:        request.GetTags(),
	})
	if err != nil {
		_ = s.storage.Delete(filename)
		return nil, pinError(err, "failed to create pin")
	}
	return s.pinResponse(pin), nil
}

func (s *Server) UpdatePin(
	ctx context.Context,
	request *pinv1.UpdatePinRequest,
) (*pinv1.PinResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if request == nil || request.GetPinId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "invalid pin id")
	}
	if request.GetClearDescription() && request.Description != nil || request.Description != nil && strings.TrimSpace(request.GetDescription()) == "" {
		return nil, status.Error(codes.InvalidArgument, "invalid pin data")
	}

	var name *string
	if request.Name != nil {
		value := request.GetName()
		name = &value
	}
	var description *string
	descriptionSet := request.GetClearDescription() || request.Description != nil
	if request.Description != nil {
		value := request.GetDescription()
		description = &value
	}
	pin, err := s.pins.Update(ctx, userID, int(request.GetPinId()), domain.UpdatePinInput{
		Name:        name,
		Description: description,
	}, descriptionSet)
	if err != nil {
		return nil, pinError(err, "update pin")
	}
	return s.pinResponse(pin), nil
}

func (s *Server) DeletePin(
	ctx context.Context,
	request *pinv1.DeletePinRequest,
) (*emptypb.Empty, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if request == nil || request.GetPinId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "invalid pin id")
	}
	pin, err := s.pins.Delete(ctx, userID, int(request.GetPinId()))
	if err != nil {
		return nil, pinError(err, "delete pin")
	}
	if s.storage != nil && images.IsStoredFilename(pin.ImageURL) {
		if err := s.storage.Delete(pin.ImageURL); err != nil {
			s.logger.ErrorContext(ctx, "failed to delete pin image", "pin_id", request.GetPinId(), "error", err)
		}
	}
	return &emptypb.Empty{}, nil
}

func (s *Server) SearchPins(
	ctx context.Context,
	request *pinv1.SearchPinsRequest,
) (*pinv1.SearchPinsResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid search parameters")
	}
	limit := int(request.GetLimit())
	if limit == 0 {
		limit = 20
	}
	pins, err := s.search.SearchPins(ctx, request.GetQuery(), limit, int(request.GetOffset()))
	if err != nil {
		return nil, pinError(err, "invalid search parameters")
	}
	response := &pinv1.SearchPinsResponse{Pins: make([]*pinv1.PinResponse, 0, len(pins))}
	for _, pin := range pins {
		response.Pins = append(response.Pins, s.pinResponse(pin))
	}
	return response, nil
}

func (s *Server) SearchDesks(
	ctx context.Context,
	request *pinv1.SearchDesksRequest,
) (*pinv1.DeskListResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid search parameters")
	}
	limit := int(request.GetLimit())
	if limit == 0 {
		limit = 20
	}
	visitorID, err := grpcmiddleware.UserID(ctx, s.tokens, true, false)
	if err != nil {
		return nil, err
	}
	desks, err := s.search.SearchDesks(ctx, request.GetQuery(), limit, int(request.GetOffset()), visitorID)
	if err != nil {
		return nil, pinError(err, "invalid search parameters")
	}
	return s.deskListResponse(desks), nil
}

func (s *Server) CreateDesk(
	ctx context.Context,
	request *pinv1.CreateDeskRequest,
) (*pinv1.DeskResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if request == nil || utf8.RuneCountInString(request.GetName()) > 255 || request.GetEntryStatus() < 0 || request.GetEntryStatus() > 2 || (request.Description != nil && utf8.RuneCountInString(request.GetDescription()) > 2000) {
		return nil, status.Error(codes.InvalidArgument, "Некорректные данные доски")
	}
	if len(request.GetAvatarData()) > int(images.MaxUploadSize) {
		return nil, status.Error(codes.ResourceExhausted, "Размер изображения не должен превышать 10 МиБ")
	}
	var description *string
	if request.Description != nil {
		value := request.GetDescription()
		description = &value
	}
	var avatar io.Reader
	if len(request.GetAvatarData()) > 0 {
		avatar = bytes.NewReader(request.GetAvatarData())
	}
	desk, err := s.desks.Create(ctx, userID, domain.CreateDeskInput{
		Name:        request.GetName(),
		Description: description,
		EntryStatus: int16(request.GetEntryStatus()),
		Avatar:      avatar,
	})
	if err != nil {
		return nil, pinError(err, "Не удалось создать доску")
	}
	return s.deskResponse(desk, nil), nil
}

func (s *Server) ListOwnDesks(
	ctx context.Context,
	_ *pinv1.ListOwnDesksRequest,
) (*pinv1.DeskListResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, false)
	if err != nil {
		return nil, err
	}
	desks, err := s.desks.ListOwn(ctx, userID)
	if err != nil {
		return nil, pinError(err, "Не удалось получить доски")
	}
	return s.deskListResponse(desks), nil
}

func (s *Server) ListPublicDesks(
	ctx context.Context,
	request *pinv1.ListPublicDesksRequest,
) (*pinv1.DeskListResponse, error) {
	if request == nil || request.GetUserId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "Некорректный идентификатор пользователя")
	}
	visitorID, err := grpcmiddleware.UserID(ctx, s.tokens, true, false)
	if err != nil {
		return nil, err
	}
	desks, err := s.desks.ListPublic(ctx, int(request.GetUserId()), visitorID, 100)
	if err != nil {
		return nil, pinError(err, "Не удалось получить доски")
	}
	return s.deskListResponse(desks), nil
}

func (s *Server) GetDesk(
	ctx context.Context,
	request *pinv1.GetDeskRequest,
) (*pinv1.DeskResponse, error) {
	if request == nil || request.GetDeskId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "Некорректный идентификатор доски")
	}
	viewerID, err := grpcmiddleware.UserID(ctx, s.tokens, true, false)
	if err != nil {
		return nil, err
	}
	result, err := s.desks.GetWithPins(ctx, viewerID, int(request.GetDeskId()))
	if err != nil {
		return nil, pinError(err, "Не удалось получить доску")
	}
	return s.deskResponse(result.Desk, result.Pins), nil
}

func (s *Server) GetDeskPreview(
	ctx context.Context,
	request *pinv1.GetDeskPreviewRequest,
) (*pinv1.DeskPreviewResponse, error) {
	if request == nil || request.GetDeskId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "Некорректный идентификатор доски")
	}
	viewerID, err := grpcmiddleware.UserID(ctx, s.tokens, true, false)
	if err != nil {
		return nil, err
	}
	pins, err := s.desks.GetFirstPins(ctx, viewerID, int(request.GetDeskId()))
	if err != nil {
		return nil, pinError(err, "Не удалось получить превью доски")
	}
	response := &pinv1.DeskPreviewResponse{Pins: make([]*pinv1.PinResponse, 0, len(pins))}
	for _, pin := range pins {
		response.Pins = append(response.Pins, s.pinResponse(pin))
	}
	return response, nil
}

func (s *Server) UpdateDesk(
	ctx context.Context,
	request *pinv1.UpdateDeskRequest,
) (*pinv1.DeskResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if request == nil || request.GetDeskId() < 1 || request.GetClearDescription() && request.Description != nil || request.Description != nil && strings.TrimSpace(request.GetDescription()) == "" || request.GetRemoveAvatar() && len(request.GetAvatarData()) > 0 {
		return nil, status.Error(codes.InvalidArgument, "Некорректные данные доски")
	}
	if len(request.GetAvatarData()) > int(images.MaxUploadSize) {
		return nil, status.Error(codes.ResourceExhausted, "Размер изображения не должен превышать 10 МиБ")
	}

	input := domain.UpdateDeskInput{}
	if request.Name != nil {
		name := strings.TrimSpace(request.GetName())
		input.Name = &name
	}
	if request.EntryStatus != nil {
		entryStatus := int16(request.GetEntryStatus())
		input.EntryStatus = &entryStatus
	}
	if request.GetClearDescription() {
		input.DescriptionSet = true
	} else if request.Description != nil {
		description := request.GetDescription()
		input.Description = &description
		input.DescriptionSet = true
	}
	if request.GetRemoveAvatar() {
		input.AvatarImgURLSet = true
	}
	if len(request.GetAvatarData()) > 0 {
		input.Avatar = bytes.NewReader(request.GetAvatarData())
	}

	desk, err := s.desks.Update(ctx, userID, int(request.GetDeskId()), input)
	if err != nil {
		return nil, pinError(err, "Не удалось изменить доску")
	}
	return s.deskResponse(desk, nil), nil
}

func (s *Server) DeleteDesk(
	ctx context.Context,
	request *pinv1.DeleteDeskRequest,
) (*emptypb.Empty, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if request == nil || request.GetDeskId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "Некорректный идентификатор доски")
	}
	if err := s.desks.Delete(ctx, userID, int(request.GetDeskId())); err != nil {
		return nil, pinError(err, "Не удалось удалить доску")
	}
	return &emptypb.Empty{}, nil
}

func (s *Server) AddPinToDesk(
	ctx context.Context,
	request *pinv1.AddPinToDeskRequest,
) (*emptypb.Empty, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "Некорректные идентификаторы доски и пина")
	}
	if err := s.changeDeskPin(ctx, int(request.GetDeskId()), int(request.GetPinId()), true); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *Server) RemovePinFromDesk(
	ctx context.Context,
	request *pinv1.RemovePinFromDeskRequest,
) (*emptypb.Empty, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "Некорректные идентификаторы доски и пина")
	}
	if err := s.changeDeskPin(ctx, int(request.GetDeskId()), int(request.GetPinId()), false); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *Server) changeDeskPin(ctx context.Context, deskID, pinID int, add bool) error {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return err
	}
	if deskID < 1 || pinID < 1 {
		return status.Error(codes.InvalidArgument, "Некорректные идентификаторы доски и пина")
	}
	if add {
		err = s.desks.AddPin(ctx, userID, deskID, pinID)
	} else {
		err = s.desks.RemovePin(ctx, userID, deskID, pinID)
	}
	if err != nil {
		return pinError(err, "Не удалось изменить состав доски")
	}
	return nil
}

func (s *Server) AddLike(
	ctx context.Context,
	request *pinv1.AddLikeRequest,
) (*pinv1.LikeStatsResponse, error) {
	if request == nil || request.GetPinId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "invalid pin id")
	}
	return s.changeLike(ctx, int(request.GetPinId()), true)
}

func (s *Server) RemoveLike(
	ctx context.Context,
	request *pinv1.RemoveLikeRequest,
) (*pinv1.LikeStatsResponse, error) {
	if request == nil || request.GetPinId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "invalid pin id")
	}
	return s.changeLike(ctx, int(request.GetPinId()), false)
}

func (s *Server) changeLike(ctx context.Context, pinID int, add bool) (*pinv1.LikeStatsResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if add {
		err = s.likes.Add(ctx, userID, pinID)
	} else {
		err = s.likes.Remove(ctx, userID, pinID)
	}
	if err != nil {
		return nil, pinError(err, "pin like request failed")
	}
	stats, err := s.likes.Stats(ctx, userID, pinID)
	if err != nil {
		return nil, pinError(err, "pin like request failed")
	}
	return &pinv1.LikeStatsResponse{LikesCount: int64(stats.Count), LikedByMe: stats.LikedByMe}, nil
}

func (s *Server) GetLikeStats(
	ctx context.Context,
	request *pinv1.GetLikeStatsRequest,
) (*pinv1.LikeStatsResponse, error) {
	if request == nil || request.GetPinId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "invalid pin id")
	}
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, true, false)
	if err != nil {
		return nil, err
	}
	stats, err := s.likes.Stats(ctx, userID, int(request.GetPinId()))
	if err != nil {
		return nil, pinError(err, "pin like request failed")
	}
	return &pinv1.LikeStatsResponse{LikesCount: int64(stats.Count), LikedByMe: stats.LikedByMe}, nil
}

func (s *Server) GetImage(
	_ context.Context,
	request *pinv1.GetImageRequest,
) (*pinv1.GetImageResponse, error) {
	filename := ""
	if request != nil {
		filename = request.GetFilename()
	}
	if !validImageFilename(filename) {
		return nil, status.Error(codes.InvalidArgument, "Некорректное имя файла изображения")
	}
	path := filepath.Join(s.imageDir, filename)
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, status.Error(codes.NotFound, "изображение не найдено")
		}
		return nil, status.Error(codes.Internal, "Не удалось прочитать изображение")
	}
	if info.IsDir() {
		return nil, status.Error(codes.NotFound, "изображение не найдено")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, status.Error(codes.NotFound, "изображение не найдено")
		}
		return nil, status.Error(codes.Internal, "Не удалось прочитать изображение")
	}
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(filename)))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return &pinv1.GetImageResponse{
		FileData:    content,
		ContentType: contentType,
		ModifiedAt:  timestamppb.New(info.ModTime().UTC()),
	}, nil
}

func (s *Server) pinResponse(pin domain.Pin) *pinv1.PinResponse {
	return &pinv1.PinResponse{
		PinId:       int32(pin.ID),
		CreatorId:   int32(pin.CreatorID),
		ImageUrl:    images.PublicURL(s.baseURL, pin.ImageURL),
		Name:        pin.Name,
		Description: copyString(pin.Description),
		CreatedAt:   timestamppb.New(pin.CreatedAt),
	}
}

func (s *Server) pinWithAuthorResponse(pin domain.PinWithAuthor) *pinv1.PinResponse {
	response := s.pinResponse(pin.Pin)
	if pin.Author.ID < 1 {
		return response
	}
	author := &pinv1.AuthorResponse{
		UserId:         int32(pin.Author.ID),
		Name:           pin.Author.Name,
		UserTag:        pin.Author.UserTag,
		FollowersCount: pin.Author.FollowersCount,
		IsSubscribed:   pin.Author.IsSubscribed,
	}
	if pin.Author.AvatarURL != nil {
		avatarURL := images.PublicURL(s.baseURL, *pin.Author.AvatarURL)
		author.AvatarUrl = &avatarURL
	}
	response.Author = author
	return response
}

func (s *Server) pinListResponse(page domain.Page) *pinv1.PinListResponse {
	response := &pinv1.PinListResponse{Pins: make([]*pinv1.PinResponse, 0, len(page.Pins))}
	for _, pin := range page.Pins {
		response.Pins = append(response.Pins, s.pinResponse(pin))
	}
	if page.NextCursor != nil {
		response.NextCursor = &pinv1.PinCursor{
			CreatedAt: timestamppb.New(page.NextCursor.CreatedAt),
			Id:        int32(page.NextCursor.ID),
		}
	}
	return response
}

func (s *Server) deskResponse(desk domain.Desk, pins []domain.Pin) *pinv1.DeskResponse {
	response := &pinv1.DeskResponse{
		DeskId:      int32(desk.ID),
		CreatorId:   int32(desk.CreatorID),
		Name:        desk.Name,
		Description: copyString(desk.Description),
		EntryStatus: int32(desk.EntryStatus),
		CreatedAt:   timestamppb.New(desk.CreatedAt),
	}
	if desk.AvatarImgURL != nil {
		avatarURL := images.PublicURL(s.baseURL, *desk.AvatarImgURL)
		response.AvatarImgUrl = &avatarURL
	}
	if pins != nil {
		response.Pins = make([]*pinv1.PinResponse, 0, len(pins))
		for _, pin := range pins {
			response.Pins = append(response.Pins, s.pinResponse(pin))
		}
	}
	return response
}

func (s *Server) deskListResponse(desks []domain.Desk) *pinv1.DeskListResponse {
	response := &pinv1.DeskListResponse{Desks: make([]*pinv1.DeskResponse, 0, len(desks))}
	for _, desk := range desks {
		response.Desks = append(response.Desks, s.deskResponse(desk, nil))
	}
	return response
}

func copyString(value *string) *string {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}

func validImageFilename(filename string) bool {
	if filename == "" || filepath.Base(filename) != filename || strings.ContainsAny(filename, `/\\`) {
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
		return status.Error(codes.InvalidArgument, fallback)
	case errors.Is(err, domain.ErrPinNotFound), errors.Is(err, domain.ErrDeskNotFound):
		return status.Error(codes.NotFound, fallback)
	case errors.Is(err, domain.ErrDeskForbidden), errors.Is(err, domain.ErrPinForbidden):
		return status.Error(codes.PermissionDenied, fallback)
	case errors.Is(err, domain.ErrImageTooLarge):
		return status.Error(codes.ResourceExhausted, "Размер изображения не должен превышать 10 МиБ")
	case errors.Is(err, domain.ErrInvalidImage):
		return status.Error(codes.InvalidArgument, "Поддерживаются только изображения JPEG, PNG, GIF и WEBP")
	default:
		return status.Error(codes.Internal, fallback)
	}
}
