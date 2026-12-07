package grpc

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"2026_2_PinPals/chat_service/domain"
	"2026_2_PinPals/chat_service/usecase"
	chatv1 "2026_2_PinPals/gen/chat/v1"
	"2026_2_PinPals/pkg/grpcapi"
	"2026_2_PinPals/pkg/grpcmiddleware"
	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

const streamBufferSize = 32

// legacyConnectStream is deliberately private to the delivery layer. The
// external gRPC contract uses typed ChatClientFrame/ChatServerFrame values;
// this interface lets the existing stream orchestration remain unchanged.
type legacyConnectStream interface {
	Context() context.Context
	Recv() (*structpb.Struct, error)
	Send(*structpb.Struct) error
}

type Server struct {
	chatv1.UnimplementedChatServiceServer

	service *usecase.Service
	tokens  *middleware.TokenManager
	baseURL string
	logger  *slog.Logger

	hub *streamHub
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
		hub:     newStreamHub(),
	}
}

func (s *Server) HasAccess(
	ctx context.Context,
	request *structpb.Struct,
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

	var input struct {
		ChatID int `json:"chat_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.ChatID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректный ID чата",
		)
	}

	allowed, err := s.service.HasAccess(
		ctx,
		userID,
		input.ChatID,
	)
	if err != nil {
		return nil, chatError(
			err,
			"не удалось проверить доступ к чату",
		)
	}

	return grpcapi.Encode(
		map[string]any{
			"allowed": allowed,
		},
	)
}

func (s *Server) CreateChat(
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
		UserID int `json:"user_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.UserID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректный пользователь",
		)
	}

	chat, err := s.service.CreateChat(
		ctx,
		userID,
		input.UserID,
	)
	if err != nil {
		return nil, chatError(
			err,
			"не удалось создать чат",
		)
	}

	return grpcapi.Encode(
		s.chatResponse(chat),
	)
}

func (s *Server) ListChats(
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

	chats, err := s.service.ListChats(
		ctx,
		userID,
	)
	if err != nil {
		return nil, chatError(
			err,
			"не удалось получить список чатов",
		)
	}

	response := make(
		[]chatResponse,
		0,
		len(chats),
	)

	for _, chat := range chats {
		response = append(
			response,
			s.chatResponse(chat),
		)
	}

	return grpcapi.Encode(response)
}

func (s *Server) ListMessages(
	ctx context.Context,
	request *structpb.Struct,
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

	var input struct {
		ChatID   int `json:"chat_id"`
		Limit    int `json:"limit"`
		BeforeID int `json:"before_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.ChatID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректные параметры запроса",
		)
	}

	if input.Limit == 0 {
		input.Limit = 50
	}

	messages, err := s.service.ListMessages(
		ctx,
		userID,
		input.ChatID,
		input.Limit,
		input.BeforeID,
	)
	if err != nil {
		return nil, chatError(
			err,
			"не удалось получить сообщения",
		)
	}

	response := make(
		[]messageResponse,
		0,
		len(messages),
	)

	for _, message := range messages {
		response = append(
			response,
			messageResponseFromDomain(message),
		)
	}

	return grpcapi.Encode(response)
}

func (s *Server) SendMessage(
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
		ChatID    int    `json:"chat_id"`
		Body      string `json:"body"`
		RelatedTo *int   `json:"related_to"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.ChatID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректное сообщение",
		)
	}

	message, err := s.service.CreateMessage(
		ctx,
		input.ChatID,
		userID,
		input.Body,
		input.RelatedTo,
	)
	if err != nil {
		return nil, chatError(
			err,
			"не удалось отправить сообщение",
		)
	}

	s.hub.publish(
		input.ChatID,
		messageEvent(message),
	)

	return grpcapi.Encode(
		messageResponseFromDomain(message),
	)
}

func (s *Server) DeleteMessage(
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
		ChatID    int `json:"chat_id"`
		MessageID int `json:"message_id"`
	}

	if err := grpcapi.Decode(request, &input); err != nil ||
		input.ChatID < 1 ||
		input.MessageID < 1 {
		return nil, status.Error(
			codes.InvalidArgument,
			"некорректные идентификаторы",
		)
	}

	if err := s.service.DeleteMessage(
		ctx,
		input.ChatID,
		input.MessageID,
		userID,
	); err != nil {
		return nil, chatError(
			err,
			"не удалось удалить сообщение",
		)
	}

	s.hub.publish(
		input.ChatID,
		deletedEvent(input.ChatID, input.MessageID),
	)

	return grpcapi.Encode(
		map[string]any{"ok": true},
	)
}

// Connect — двунаправленный gRPC-поток.
// Первый кадр содержит chat_id.
// Следующие кадры содержат события из WebSocket.
func (s *Server) ConnectLegacy(
	stream legacyConnectStream,
) error {
	ctx := stream.Context()

	userID, err := grpcmiddleware.UserID(
		ctx,
		s.tokens,
		false,
		false,
	)
	if err != nil {
		return err
	}

	initial, err := stream.Recv()
	if err != nil {
		return err
	}

	var handshake struct {
		ChatID int `json:"chat_id"`
	}

	if err := grpcapi.Decode(initial, &handshake); err != nil ||
		handshake.ChatID < 1 {
		return status.Error(
			codes.InvalidArgument,
			"некорректный ID чата",
		)
	}

	allowed, err := s.service.HasAccess(
		ctx,
		userID,
		handshake.ChatID,
	)
	if err != nil {
		return chatError(
			err,
			"не удалось проверить доступ к чату",
		)
	}

	if !allowed {
		return status.Error(
			codes.NotFound,
			"чат не найден",
		)
	}

	streamContext, cancel := context.WithCancel(ctx)
	defer cancel()

	events, unsubscribe := s.hub.subscribe(
		handshake.ChatID,
		cancel,
	)
	defer unsubscribe()

	incoming := make(chan *structpb.Struct, 1)
	receiveErr := make(chan error, 1)

	go func() {
		for {
			message, recvErr := stream.Recv()

			if recvErr != nil {
				receiveErr <- recvErr
				return
			}

			select {
			case incoming <- message:
			case <-streamContext.Done():
				return
			}
		}
	}()

	for {
		select {
		case <-streamContext.Done():
			return streamContext.Err()

		case err := <-receiveErr:
			if errors.Is(err, context.Canceled) ||
				errors.Is(err, io.EOF) {
				return nil
			}

			return err

		case request := <-incoming:
			if err := s.handleStreamMessage(
				ctx,
				userID,
				handshake.ChatID,
				request,
				stream,
			); err != nil {
				s.logger.WarnContext(
					ctx,
					"chat stream message rejected",
					"chat_id",
					handshake.ChatID,
					"user_id",
					userID,
					"error",
					err,
				)
			}

		case event := <-events:
			if err := stream.Send(event); err != nil {
				return err
			}
		}
	}
}

func (s *Server) handleStreamMessage(
	ctx context.Context,
	userID int,
	chatID int,
	request *structpb.Struct,
	stream legacyConnectStream,
) error {
	var input struct {
		Type      string `json:"type"`
		Body      string `json:"body"`
		RelatedTo *int   `json:"related_to"`
	}

	if err := grpcapi.Decode(request, &input); err != nil {
		return s.sendStreamError(
			stream,
			"некорректный JSON",
		)
	}

	if input.Type == "invalid_json" {
		return s.sendStreamError(
			stream,
			"некорректный JSON",
		)
	}

	if input.Type != "message" {
		return s.sendStreamError(
			stream,
			"неподдерживаемый тип события",
		)
	}

	message, err := s.service.CreateMessage(
		ctx,
		chatID,
		userID,
		input.Body,
		input.RelatedTo,
	)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrValidation):
			return s.sendStreamError(
				stream,
				"некорректное сообщение",
			)

		case errors.Is(err, domain.ErrMessageNotFound):
			return s.sendStreamError(
				stream,
				"сообщение для ответа не найдено",
			)

		default:
			return s.sendStreamError(
				stream,
				"не удалось отправить сообщение",
			)
		}
	}

	s.hub.publish(
		chatID,
		messageEvent(message),
	)

	return nil
}

func (s *Server) sendStreamError(
	stream legacyConnectStream,
	message string,
) error {
	payload, err := grpcapi.Struct(
		map[string]any{
			"type":  "error",
			"error": message,
		},
	)
	if err != nil {
		return err
	}

	return stream.Send(payload)
}

func (s *Server) chatResponse(
	chat domain.Chat,
) chatResponse {
	participant := chat.Participant

	if participant.AvatarURL != nil {
		publicURL := images.PublicURL(
			s.baseURL,
			*participant.AvatarURL,
		)

		participant.AvatarURL = &publicURL
	}

	response := chatResponse{
		ID:          chat.ID,
		Name:        chat.Name,
		Participant: participant,
		CreatedAt:   chat.CreatedAt,
		UpdatedAt:   chat.UpdatedAt,
	}

	if chat.LastMessage != nil {
		message := messageResponseFromDomain(
			*chat.LastMessage,
		)

		response.LastMessage = &message
	}

	return response
}

type chatResponse struct {
	ID          int                `json:"chat_id"`
	Name        string             `json:"name"`
	Participant domain.Participant `json:"participant"`
	LastMessage *messageResponse   `json:"last_message,omitempty"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

type messageResponse struct {
	ID         int        `json:"message_id"`
	ChatID     int        `json:"chat_id"`
	AuthorID   int        `json:"author_id"`
	AuthorName string     `json:"author_name"`
	AuthorTag  string     `json:"author_tag"`
	Body       string     `json:"body"`
	RelatedTo  *int       `json:"related_to,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	DeletedAt  *time.Time `json:"deleted_at,omitempty"`
}

func messageResponseFromDomain(
	message domain.MessageView,
) messageResponse {
	return messageResponse{
		ID:         message.ID,
		ChatID:     message.ChatID,
		AuthorID:   message.AuthorID,
		AuthorName: message.AuthorName,
		AuthorTag:  message.AuthorTag,
		Body:       message.Body,
		RelatedTo:  message.RelatedTo,
		CreatedAt:  message.CreatedAt,
		DeletedAt:  message.DeletedAt,
	}
}

func messageEvent(
	message domain.MessageView,
) *structpb.Struct {
	payload, _ := grpcapi.Struct(
		map[string]any{
			"type":    "message",
			"message": messageResponseFromDomain(message),
		},
	)

	return payload
}

func deletedEvent(
	chatID int,
	messageID int,
) *structpb.Struct {
	payload, _ := grpcapi.Struct(
		map[string]any{
			"type":       "message_deleted",
			"chat_id":    chatID,
			"message_id": messageID,
		},
	)

	return payload
}

func chatError(err error, fallback string) error {
	switch {
	case errors.Is(err, domain.ErrValidation):
		return status.Error(
			codes.InvalidArgument,
			"некорректные данные",
		)

	case errors.Is(err, domain.ErrUserNotFound):
		return status.Error(
			codes.NotFound,
			"пользователь не найден",
		)

	case errors.Is(err, domain.ErrChatNotFound),
		errors.Is(err, domain.ErrMessageNotFound):
		return status.Error(
			codes.NotFound,
			"чат или сообщение не найдено",
		)

	default:
		return status.Error(
			codes.Internal,
			fallback,
		)
	}
}

func (s *Server) CloseAll() {
	s.hub.CloseAll()
}

type streamSubscriber struct {
	events chan *structpb.Struct
	cancel context.CancelFunc
}

type streamHub struct {
	mu    sync.RWMutex
	rooms map[int]map[*streamSubscriber]struct{}
}

func newStreamHub() *streamHub {
	return &streamHub{
		rooms: make(
			map[int]map[*streamSubscriber]struct{},
		),
	}
}

func (h *streamHub) subscribe(
	chatID int,
	cancel context.CancelFunc,
) (<-chan *structpb.Struct, func()) {
	subscriber := &streamSubscriber{
		events: make(chan *structpb.Struct, streamBufferSize),
		cancel: cancel,
	}

	h.mu.Lock()

	if h.rooms[chatID] == nil {
		h.rooms[chatID] = make(
			map[*streamSubscriber]struct{},
		)
	}

	h.rooms[chatID][subscriber] = struct{}{}

	h.mu.Unlock()

	return subscriber.events, func() {
		h.mu.Lock()

		delete(h.rooms[chatID], subscriber)

		if len(h.rooms[chatID]) == 0 {
			delete(h.rooms, chatID)
		}

		h.mu.Unlock()
	}
}

func (h *streamHub) publish(
	chatID int,
	event *structpb.Struct,
) {
	h.mu.RLock()

	subscribers := make(
		[]*streamSubscriber,
		0,
		len(h.rooms[chatID]),
	)

	for subscriber := range h.rooms[chatID] {
		subscribers = append(
			subscribers,
			subscriber,
		)
	}

	h.mu.RUnlock()

	for _, subscriber := range subscribers {
		select {
		case subscriber.events <- event:

		default:
			subscriber.cancel()
		}
	}
}

func (h *streamHub) CloseAll() {
	h.mu.RLock()

	subscribers := make(
		[]*streamSubscriber,
		0,
	)

	for _, room := range h.rooms {
		for subscriber := range room {
			subscribers = append(
				subscribers,
				subscriber,
			)
		}
	}

	h.mu.RUnlock()

	for _, subscriber := range subscribers {
		subscriber.cancel()
	}
}
