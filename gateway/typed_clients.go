package gateway

import (
	"context"
	"fmt"

	authv1 "2026_2_PinPals/gen/auth/v1"
	chatv1 "2026_2_PinPals/gen/chat/v1"
	pinv1 "2026_2_PinPals/gen/pin/v1"
	userv1 "2026_2_PinPals/gen/user/v1"
	"2026_2_PinPals/pkg/grpcapi"

	"math"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// The interfaces below are private gateway-facing adapters. HTTP handlers use
// a compact JSON-shaped representation, while the actual network calls use
// only the concrete protobuf messages declared in proto/*/v1/*.proto.
type authRPC interface {
	Register(context.Context, *structpb.Struct) (*structpb.Struct, error)
	Login(context.Context, *structpb.Struct) (*structpb.Struct, error)
	Logout(context.Context, *structpb.Struct) (*structpb.Struct, error)
}

type userRPC interface {
	GetMe(context.Context, *structpb.Struct) (*structpb.Struct, error)
	GetUser(context.Context, *structpb.Struct) (*structpb.Struct, error)
	UpdateMe(context.Context, *structpb.Struct) (*structpb.Struct, error)
	DeleteMe(context.Context, *structpb.Struct) (*structpb.Struct, error)
	SearchUsers(context.Context, *structpb.Struct) (*structpb.Struct, error)
	Subscribe(context.Context, *structpb.Struct) (*structpb.Struct, error)
	Unsubscribe(context.Context, *structpb.Struct) (*structpb.Struct, error)
}

type pinRPC interface {
	ListPins(context.Context, *structpb.Struct) (*structpb.Struct, error)
	GetPin(context.Context, *structpb.Struct) (*structpb.Struct, error)
	CreatePin(context.Context, *structpb.Struct) (*structpb.Struct, error)
	UpdatePin(context.Context, *structpb.Struct) (*structpb.Struct, error)
	DeletePin(context.Context, *structpb.Struct) (*structpb.Struct, error)
	SearchPins(context.Context, *structpb.Struct) (*structpb.Struct, error)
	SearchDesks(context.Context, *structpb.Struct) (*structpb.Struct, error)
	CreateDesk(context.Context, *structpb.Struct) (*structpb.Struct, error)
	ListOwnDesks(context.Context, *structpb.Struct) (*structpb.Struct, error)
	ListPublicDesks(context.Context, *structpb.Struct) (*structpb.Struct, error)
	GetDesk(context.Context, *structpb.Struct) (*structpb.Struct, error)
	GetDeskPreview(context.Context, *structpb.Struct) (*structpb.Struct, error)
	UpdateDesk(context.Context, *structpb.Struct) (*structpb.Struct, error)
	DeleteDesk(context.Context, *structpb.Struct) (*structpb.Struct, error)
	AddPinToDesk(context.Context, *structpb.Struct) (*structpb.Struct, error)
	RemovePinFromDesk(context.Context, *structpb.Struct) (*structpb.Struct, error)
	AddLike(context.Context, *structpb.Struct) (*structpb.Struct, error)
	RemoveLike(context.Context, *structpb.Struct) (*structpb.Struct, error)
	GetLikeStats(context.Context, *structpb.Struct) (*structpb.Struct, error)
	GetImage(context.Context, *structpb.Struct) (*structpb.Struct, error)
}

type chatStream interface {
	Send(*structpb.Struct) error
	Recv() (*structpb.Struct, error)
}

type chatRPC interface {
	HasAccess(context.Context, *structpb.Struct) (*structpb.Struct, error)
	CreateChat(context.Context, *structpb.Struct) (*structpb.Struct, error)
	ListChats(context.Context, *structpb.Struct) (*structpb.Struct, error)
	ListMessages(context.Context, *structpb.Struct) (*structpb.Struct, error)
	SendMessage(context.Context, *structpb.Struct) (*structpb.Struct, error)
	DeleteMessage(context.Context, *structpb.Struct) (*structpb.Struct, error)
	Connect(context.Context, ...grpc.CallOption) (chatStream, error)
}

func typedRequest(payload *structpb.Struct, message proto.Message) error {
	if err := grpcapi.StructToProto(payload, message); err != nil {
		return status.Error(codes.InvalidArgument, "некорректные параметры запроса")
	}
	return nil
}

func typedResponse(message proto.Message) (*structpb.Struct, error) {
	response, err := grpcapi.ProtoToStruct(message)
	if err != nil {
		return nil, status.Error(codes.Internal, "не удалось обработать ответ сервиса")
	}
	return response, nil
}

type authClientAdapter struct{ client authv1.AuthServiceClient }

func (a authClientAdapter) Register(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(authv1.RegisterRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.Register(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a authClientAdapter) Login(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(authv1.LoginRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.Login(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a authClientAdapter) Logout(ctx context.Context, _ *structpb.Struct) (*structpb.Struct, error) {
	response, err := a.client.Logout(ctx, &authv1.LogoutRequest{})
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

type userClientAdapter struct{ client userv1.UserServiceClient }

func (a userClientAdapter) GetMe(ctx context.Context, _ *structpb.Struct) (*structpb.Struct, error) {
	response, err := a.client.GetMe(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a userClientAdapter) GetUser(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(userv1.GetUserRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.GetUser(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a userClientAdapter) UpdateMe(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(userv1.UpdateMeRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.UpdateMe(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a userClientAdapter) DeleteMe(ctx context.Context, _ *structpb.Struct) (*structpb.Struct, error) {
	response, err := a.client.DeleteMe(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a userClientAdapter) SearchUsers(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(userv1.SearchUsersRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.SearchUsers(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a userClientAdapter) Subscribe(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(userv1.UserIDRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.Subscribe(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a userClientAdapter) Unsubscribe(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(userv1.UserIDRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.Unsubscribe(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

type pinClientAdapter struct{ client pinv1.PinServiceClient }

func (a pinClientAdapter) ListPins(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.ListPinsRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.ListPins(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) GetPin(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.GetPinRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.GetPin(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) CreatePin(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.CreatePinRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.CreatePin(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) UpdatePin(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.UpdatePinRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.UpdatePin(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) DeletePin(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.DeletePinRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.DeletePin(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) SearchPins(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.SearchRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.SearchPins(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) SearchDesks(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.SearchRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.SearchDesks(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) CreateDesk(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.CreateDeskRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.CreateDesk(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) ListOwnDesks(ctx context.Context, _ *structpb.Struct) (*structpb.Struct, error) {
	response, err := a.client.ListOwnDesks(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) ListPublicDesks(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.UserIDRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.ListPublicDesks(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) GetDesk(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.GetDeskRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.GetDesk(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) GetDeskPreview(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.GetDeskRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.GetDeskPreview(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) UpdateDesk(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.UpdateDeskRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.UpdateDesk(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) DeleteDesk(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.DeleteDeskRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.DeleteDesk(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) AddPinToDesk(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.DeskPinRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.AddPinToDesk(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) RemovePinFromDesk(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.DeskPinRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.RemovePinFromDesk(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) AddLike(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.PinIDRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.AddLike(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) RemoveLike(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.PinIDRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.RemoveLike(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) GetLikeStats(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.PinIDRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.GetLikeStats(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a pinClientAdapter) GetImage(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(pinv1.GetImageRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.GetImage(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

type chatClientAdapter struct{ client chatv1.ChatServiceClient }

func (a chatClientAdapter) HasAccess(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(chatv1.HasAccessRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.HasAccess(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a chatClientAdapter) CreateChat(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(chatv1.CreateChatRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.CreateChat(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a chatClientAdapter) ListChats(ctx context.Context, _ *structpb.Struct) (*structpb.Struct, error) {
	response, err := a.client.ListChats(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a chatClientAdapter) ListMessages(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(chatv1.ListMessagesRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.ListMessages(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a chatClientAdapter) SendMessage(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(chatv1.SendMessageRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.SendMessage(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a chatClientAdapter) DeleteMessage(ctx context.Context, payload *structpb.Struct) (*structpb.Struct, error) {
	request := new(chatv1.DeleteMessageRequest)
	if err := typedRequest(payload, request); err != nil {
		return nil, err
	}
	response, err := a.client.DeleteMessage(ctx, request)
	if err != nil {
		return nil, err
	}
	return typedResponse(response)
}

func (a chatClientAdapter) Connect(ctx context.Context, opts ...grpc.CallOption) (chatStream, error) {
	stream, err := a.client.Connect(ctx, opts...)
	if err != nil {
		return nil, err
	}
	return &chatClientStreamAdapter{stream: stream}, nil
}

type chatClientStreamAdapter struct {
	stream chatv1.ChatService_ConnectClient

	mu            sync.Mutex
	handshakeSent bool
}

func (s *chatClientStreamAdapter) Send(
	payload *structpb.Struct,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fields := map[string]any{}
	if payload != nil {
		fields = payload.AsMap()
	}

	// Первый кадр потока — обязательное рукопожатие с chat_id.
	// Некорректное рукопожатие передаём серверу с chat_id = 0,
	// чтобы он вернул прежнюю ошибку "некорректный ID чата".
	if !s.handshakeSent {
		frame := new(chatv1.ChatClientFrame)

		if len(fields) == 1 {
			rawChatID, exists := fields["chat_id"]
			if exists {
				chatID, ok := rawChatID.(float64)

				if ok &&
					!math.IsNaN(chatID) &&
					!math.IsInf(chatID, 0) &&
					math.Trunc(chatID) == chatID &&
					chatID >= 1 &&
					chatID <= float64(1<<31-1) {
					frame.ChatId = int32(chatID)
				}
			}
		}

		if err := s.stream.Send(frame); err != nil {
			return err
		}

		s.handshakeSent = true
		return nil
	}

	// После рукопожатия разрешены только поля старого
	// формата события чата.
	for key := range fields {
		switch key {
		case "type", "body", "related_to":
			// Допустимое поле.
		default:
			return s.sendInvalidJSON()
		}
	}

	var eventType string

	if rawType, exists := fields["type"]; exists && rawType != nil {
		parsedType, ok := rawType.(string)
		if !ok {
			return s.sendInvalidJSON()
		}
		eventType = parsedType
	}

	var body string

	if rawBody, exists := fields["body"]; exists && rawBody != nil {
		parsedBody, ok := rawBody.(string)
		if !ok {
			return s.sendInvalidJSON()
		}
		body = parsedBody
	}

	var relatedTo *int32

	if rawRelatedTo, exists := fields["related_to"]; exists &&
		rawRelatedTo != nil {

		number, ok := rawRelatedTo.(float64)
		if !ok ||
			math.IsNaN(number) ||
			math.IsInf(number, 0) ||
			math.Trunc(number) != number ||
			number < float64(-1<<31) ||
			number > float64(1<<31-1) {
			return s.sendInvalidJSON()
		}

		value := int32(number)
		relatedTo = &value
	}

	frame := new(chatv1.ChatClientFrame)

	switch eventType {
	case "message":
		frame.Type = chatv1.ChatClientEventType_CHAT_CLIENT_EVENT_MESSAGE
		frame.Body = body

		if relatedTo != nil {
			frame.RelatedTo = wrapperspb.Int32(*relatedTo)
		}

	case "invalid_json":
		frame.Type = chatv1.ChatClientEventType_CHAT_CLIENT_EVENT_INVALID_JSON

	default:
		frame.Type = chatv1.ChatClientEventType_CHAT_CLIENT_EVENT_UNSUPPORTED
	}

	return s.stream.Send(frame)
}

func (s *chatClientStreamAdapter) sendInvalidJSON() error {
	frame := &chatv1.ChatClientFrame{
		Type: chatv1.ChatClientEventType_CHAT_CLIENT_EVENT_INVALID_JSON,
	}

	return s.stream.Send(frame)
}

func (s chatClientStreamAdapter) Recv() (*structpb.Struct, error) {
	frame, err := s.stream.Recv()
	if err != nil {
		return nil, err
	}

	fields := make(map[string]any, 4)
	switch frame.GetType() {
	case chatv1.ChatServerEventType_CHAT_SERVER_EVENT_MESSAGE:
		message, err := grpcapi.ProtoToStruct(frame.GetMessage())
		if err != nil {
			return nil, err
		}
		fields["type"] = "message"
		fields["message"] = message.AsMap()

	case chatv1.ChatServerEventType_CHAT_SERVER_EVENT_MESSAGE_DELETED:
		fields["type"] = "message_deleted"
		fields["chat_id"] = int(frame.GetChatId())
		fields["message_id"] = int(frame.GetMessageId())

	case chatv1.ChatServerEventType_CHAT_SERVER_EVENT_ERROR:
		fields["type"] = "error"
		fields["error"] = frame.GetError()

	default:
		return nil, fmt.Errorf("неподдерживаемое событие chat-service")
	}

	return structpb.NewStruct(fields)
}

func numberFromStruct(value any) int {
	if number, ok := value.(float64); ok {
		return int(number)
	}
	if number, ok := value.(int); ok {
		return number
	}
	return 0
}
