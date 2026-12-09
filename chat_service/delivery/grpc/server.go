package grpc

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"

	"2026_2_PinPals/chat_service/domain"
	"2026_2_PinPals/chat_service/usecase"
	chatv1 "2026_2_PinPals/gen/chat/v1"
	"2026_2_PinPals/pkg/grpcmiddleware"
	"2026_2_PinPals/pkg/images"
	"2026_2_PinPals/pkg/middleware"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const streamBufferSize = 32

type Server struct {
	chatv1.UnimplementedChatServiceServer

	service *usecase.Service
	tokens  *middleware.TokenManager
	baseURL string
	logger  *slog.Logger
	hub     *streamHub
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
	request *chatv1.HasAccessRequest,
) (*chatv1.HasAccessResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, false)
	if err != nil {
		return nil, err
	}
	if request == nil || request.GetChatId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "некорректный ID чата")
	}
	allowed, err := s.service.HasAccess(ctx, userID, int(request.GetChatId()))
	if err != nil {
		return nil, chatError(err, "не удалось проверить доступ к чату")
	}
	return &chatv1.HasAccessResponse{Allowed: allowed}, nil
}

func (s *Server) CreateChat(
	ctx context.Context,
	request *chatv1.CreateChatRequest,
) (*chatv1.ChatResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if request == nil || request.GetUserId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "некорректный пользователь")
	}
	chat, err := s.service.CreateChat(ctx, userID, int(request.GetUserId()))
	if err != nil {
		return nil, chatError(err, "не удалось создать чат")
	}
	return s.chatResponse(chat), nil
}

func (s *Server) ListChats(
	ctx context.Context,
	_ *chatv1.ListChatsRequest,
) (*chatv1.ListChatsResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, false)
	if err != nil {
		return nil, err
	}
	chats, err := s.service.ListChats(ctx, userID)
	if err != nil {
		return nil, chatError(err, "не удалось получить список чатов")
	}
	response := &chatv1.ListChatsResponse{Items: make([]*chatv1.ChatResponse, 0, len(chats))}
	for _, chat := range chats {
		response.Items = append(response.Items, s.chatResponse(chat))
	}
	return response, nil
}

func (s *Server) ListMessages(
	ctx context.Context,
	request *chatv1.ListMessagesRequest,
) (*chatv1.ListMessagesResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, false)
	if err != nil {
		return nil, err
	}
	if request == nil || request.GetChatId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "некорректные параметры запроса")
	}
	limit := int(request.GetLimit())
	if limit == 0 {
		limit = 50
	}
	messages, err := s.service.ListMessages(ctx, userID, int(request.GetChatId()), limit, int(request.GetBeforeId()))
	if err != nil {
		return nil, chatError(err, "не удалось получить сообщения")
	}
	response := &chatv1.ListMessagesResponse{Items: make([]*chatv1.MessageResponse, 0, len(messages))}
	for _, message := range messages {
		response.Items = append(response.Items, messageResponseFromDomain(message))
	}
	return response, nil
}

func (s *Server) SendMessage(
	ctx context.Context,
	request *chatv1.SendMessageRequest,
) (*chatv1.MessageResponse, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if request == nil || request.GetChatId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "некорректное сообщение")
	}
	var relatedTo *int
	if request.RelatedTo != nil {
		value := int(request.GetRelatedTo())
		relatedTo = &value
	}
	message, err := s.service.CreateMessage(ctx, int(request.GetChatId()), userID, request.GetBody(), relatedTo)
	if err != nil {
		return nil, chatError(err, "не удалось отправить сообщение")
	}
	s.hub.publish(int(request.GetChatId()), messageEvent(message))
	return messageResponseFromDomain(message), nil
}

func (s *Server) DeleteMessage(
	ctx context.Context,
	request *chatv1.DeleteMessageRequest,
) (*emptypb.Empty, error) {
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, true)
	if err != nil {
		return nil, err
	}
	if request == nil || request.GetChatId() < 1 || request.GetMessageId() < 1 {
		return nil, status.Error(codes.InvalidArgument, "некорректные параметры запроса")
	}
	if err := s.service.DeleteMessage(ctx, int(request.GetChatId()), int(request.GetMessageId()), userID); err != nil {
		return nil, chatError(err, "не удалось удалить сообщение")
	}
	s.hub.publish(int(request.GetChatId()), deletedEvent(int(request.GetChatId()), int(request.GetMessageId())))
	return &emptypb.Empty{}, nil
}

func (s *Server) Connect(stream chatv1.ChatService_ConnectServer) error {
	ctx := stream.Context()
	userID, err := grpcmiddleware.UserID(ctx, s.tokens, false, false)
	if err != nil {
		return err
	}

	initial, err := stream.Recv()
	if err != nil {
		return err
	}
	handshake := initial.GetHandshake()
	if handshake == nil || handshake.GetChatId() < 1 {
		return status.Error(codes.InvalidArgument, "некорректный ID чата")
	}
	chatID := int(handshake.GetChatId())
	allowed, err := s.service.HasAccess(ctx, userID, chatID)
	if err != nil {
		return chatError(err, "не удалось проверить доступ к чату")
	}
	if !allowed {
		return status.Error(codes.NotFound, "чат не найден")
	}

	streamContext, cancel := context.WithCancel(ctx)
	defer cancel()
	events, unsubscribe := s.hub.subscribe(chatID, cancel)
	defer unsubscribe()

	incoming := make(chan *chatv1.ChatClientFrame, 1)
	receiveErr := make(chan error, 1)
	go func() {
		for {
			message, recvErr := stream.Recv()
			if recvErr != nil {
				select {
				case receiveErr <- recvErr:
				case <-streamContext.Done():
				}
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
		case receiveError := <-receiveErr:
			if errors.Is(receiveError, context.Canceled) || errors.Is(receiveError, io.EOF) {
				return nil
			}
			return receiveError
		case request := <-incoming:
			if err := s.handleStreamMessage(ctx, userID, chatID, request, stream); err != nil {
				s.logger.WarnContext(ctx, "chat stream message rejected", "chat_id", chatID, "user_id", userID, "error", err)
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
	request *chatv1.ChatClientFrame,
	stream chatv1.ChatService_ConnectServer,
) error {
	if request == nil {
		return s.sendStreamError(stream, "некорректный JSON")
	}
	switch frame := request.GetFrame().(type) {
	case *chatv1.ChatClientFrame_Message:
		if frame.Message == nil {
			return s.sendStreamError(stream, "некорректный JSON")
		}
		var relatedTo *int
		if frame.Message.RelatedTo != nil {
			value := int(frame.Message.GetRelatedTo())
			relatedTo = &value
		}
		message, err := s.service.CreateMessage(ctx, chatID, userID, frame.Message.GetBody(), relatedTo)
		if err != nil {
			switch {
			case errors.Is(err, domain.ErrValidation):
				return s.sendStreamError(stream, "некорректное сообщение")
			case errors.Is(err, domain.ErrMessageNotFound):
				return s.sendStreamError(stream, "сообщение для ответа не найдено")
			default:
				return s.sendStreamError(stream, "не удалось отправить сообщение")
			}
		}
		s.hub.publish(chatID, messageEvent(message))
		return nil
	case *chatv1.ChatClientFrame_Invalid:
		return s.sendStreamError(stream, "некорректный JSON")
	case *chatv1.ChatClientFrame_Unsupported:
		if frame.Unsupported == nil {
			return s.sendStreamError(stream, "неподдерживаемый тип события")
		}
		return s.sendStreamError(stream, "неподдерживаемый тип события")
	default:
		return s.sendStreamError(stream, "неподдерживаемый тип события")
	}
}

func (s *Server) sendStreamError(stream chatv1.ChatService_ConnectServer, message string) error {
	return stream.Send(&chatv1.ChatServerFrame{
		Event: &chatv1.ChatServerFrame_Error{Error: &chatv1.ChatErrorEvent{Error: message}},
	})
}

func (s *Server) chatResponse(chat domain.Chat) *chatv1.ChatResponse {
	participant := &chatv1.ParticipantResponse{
		UserId:  int32(chat.Participant.ID),
		Name:    chat.Participant.Name,
		UserTag: chat.Participant.UserTag,
	}
	if chat.Participant.AvatarURL != nil {
		avatarURL := images.PublicURL(s.baseURL, *chat.Participant.AvatarURL)
		participant.AvatarUrl = &avatarURL
	}
	response := &chatv1.ChatResponse{
		ChatId:      int32(chat.ID),
		Name:        chat.Name,
		Participant: participant,
		CreatedAt:   timestamppb.New(chat.CreatedAt),
		UpdatedAt:   timestamppb.New(chat.UpdatedAt),
	}
	if chat.LastMessage != nil {
		response.LastMessage = messageResponseFromDomain(*chat.LastMessage)
	}
	return response
}

func messageResponseFromDomain(message domain.MessageView) *chatv1.MessageResponse {
	response := &chatv1.MessageResponse{
		MessageId:  int32(message.ID),
		ChatId:     int32(message.ChatID),
		AuthorId:   int32(message.AuthorID),
		AuthorName: message.AuthorName,
		AuthorTag:  message.AuthorTag,
		Body:       message.Body,
		CreatedAt:  timestamppb.New(message.CreatedAt),
	}
	if message.RelatedTo != nil {
		relatedTo := int32(*message.RelatedTo)
		response.RelatedTo = &relatedTo
	}
	if message.DeletedAt != nil {
		response.DeletedAt = timestamppb.New(*message.DeletedAt)
	}
	return response
}

func messageEvent(message domain.MessageView) *chatv1.ChatServerFrame {
	return &chatv1.ChatServerFrame{
		Event: &chatv1.ChatServerFrame_Message{Message: &chatv1.ChatMessageEvent{Message: messageResponseFromDomain(message)}},
	}
}

func deletedEvent(chatID, messageID int) *chatv1.ChatServerFrame {
	return &chatv1.ChatServerFrame{
		Event: &chatv1.ChatServerFrame_MessageDeleted{MessageDeleted: &chatv1.ChatMessageDeletedEvent{
			ChatId:    int32(chatID),
			MessageId: int32(messageID),
		}},
	}
}

func chatError(err error, fallback string) error {
	switch {
	case errors.Is(err, domain.ErrValidation):
		return status.Error(codes.InvalidArgument, "некорректные данные")
	case errors.Is(err, domain.ErrUserNotFound):
		return status.Error(codes.NotFound, "пользователь не найден")
	case errors.Is(err, domain.ErrChatNotFound), errors.Is(err, domain.ErrMessageNotFound):
		return status.Error(codes.NotFound, "чат или сообщение не найдено")
	default:
		return status.Error(codes.Internal, fallback)
	}
}

func (s *Server) CloseAll() {
	s.hub.CloseAll()
}

type streamSubscriber struct {
	events chan *chatv1.ChatServerFrame
	cancel context.CancelFunc
}

type streamHub struct {
	mu    sync.RWMutex
	rooms map[int]map[*streamSubscriber]struct{}
}

func newStreamHub() *streamHub {
	return &streamHub{rooms: make(map[int]map[*streamSubscriber]struct{})}
}

func (h *streamHub) subscribe(chatID int, cancel context.CancelFunc) (<-chan *chatv1.ChatServerFrame, func()) {
	subscriber := &streamSubscriber{events: make(chan *chatv1.ChatServerFrame, streamBufferSize), cancel: cancel}
	h.mu.Lock()
	if h.rooms[chatID] == nil {
		h.rooms[chatID] = make(map[*streamSubscriber]struct{})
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

func (h *streamHub) publish(chatID int, event *chatv1.ChatServerFrame) {
	h.mu.RLock()
	subscribers := make([]*streamSubscriber, 0, len(h.rooms[chatID]))
	for subscriber := range h.rooms[chatID] {
		subscribers = append(subscribers, subscriber)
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
	subscribers := make([]*streamSubscriber, 0)
	for _, room := range h.rooms {
		for subscriber := range room {
			subscribers = append(subscribers, subscriber)
		}
	}
	h.mu.RUnlock()
	for _, subscriber := range subscribers {
		subscriber.cancel()
	}
}
