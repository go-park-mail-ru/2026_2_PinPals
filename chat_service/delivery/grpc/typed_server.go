package grpc

import (
	"context"
	"encoding/json"
	"fmt"

	chatv1 "2026_2_PinPals/gen/chat/v1"
	"2026_2_PinPals/pkg/grpcapi"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
)

type grpcAdapter struct {
	chatv1.UnimplementedChatServiceServer
	legacy *Server
}

func NewGRPCAdapter(server *Server) chatv1.ChatServiceServer {
	return &grpcAdapter{legacy: server}
}

func (a *grpcAdapter) HasAccess(
	ctx context.Context,
	request *chatv1.HasAccessRequest,
) (*chatv1.HasAccessResponse, error) {
	response := new(chatv1.HasAccessResponse)
	if err := adaptChatRPC(ctx, request, a.legacy.HasAccess, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) CreateChat(
	ctx context.Context,
	request *chatv1.CreateChatRequest,
) (*chatv1.ChatResponse, error) {
	response := new(chatv1.ChatResponse)
	if err := adaptChatRPC(ctx, request, a.legacy.CreateChat, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) ListChats(
	ctx context.Context,
	request *emptypb.Empty,
) (*chatv1.ChatListResponse, error) {
	response := new(chatv1.ChatListResponse)
	if err := adaptChatRPC(ctx, request, a.legacy.ListChats, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) ListMessages(
	ctx context.Context,
	request *chatv1.ListMessagesRequest,
) (*chatv1.MessageListResponse, error) {
	response := new(chatv1.MessageListResponse)
	if err := adaptChatRPC(ctx, request, a.legacy.ListMessages, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) SendMessage(
	ctx context.Context,
	request *chatv1.SendMessageRequest,
) (*chatv1.MessageResponse, error) {
	response := new(chatv1.MessageResponse)
	if err := adaptChatRPC(ctx, request, a.legacy.SendMessage, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) DeleteMessage(
	ctx context.Context,
	request *chatv1.DeleteMessageRequest,
) (*chatv1.OperationResponse, error) {
	response := new(chatv1.OperationResponse)
	if err := adaptChatRPC(ctx, request, a.legacy.DeleteMessage, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *grpcAdapter) Connect(
	stream chatv1.ChatService_ConnectServer,
) error {
	return a.legacy.ConnectLegacy(&typedServerStream{stream: stream})
}

func adaptChatRPC(
	ctx context.Context,
	request proto.Message,
	invoke func(context.Context, *structpb.Struct) (*structpb.Struct, error),
	response proto.Message,
) error {
	if err := grpcapi.Adapt(ctx, request, invoke, response); err != nil {
		if _, ok := status.FromError(err); ok {
			return err
		}
		return status.Error(codes.Internal, "не удалось обработать запрос chat-service")
	}
	return nil
}

type typedServerStream struct {
	stream chatv1.ChatService_ConnectServer
}

func (s *typedServerStream) Context() context.Context {
	return s.stream.Context()
}

func (s *typedServerStream) Recv() (*structpb.Struct, error) {
	frame, err := s.stream.Recv()
	if err != nil {
		return nil, err
	}

	fields := make(map[string]any, 4)
	switch frame.GetType() {
	case chatv1.ChatClientEventType_CHAT_CLIENT_EVENT_UNSPECIFIED:
		fields["chat_id"] = int(frame.GetChatId())

	case chatv1.ChatClientEventType_CHAT_CLIENT_EVENT_MESSAGE:
		fields["type"] = "message"
		fields["body"] = frame.GetBody()
		if frame.GetRelatedTo() != nil {
			fields["related_to"] = int(frame.GetRelatedTo().GetValue())
		}

	case chatv1.ChatClientEventType_CHAT_CLIENT_EVENT_INVALID_JSON:
		fields["type"] = "invalid_json"

	case chatv1.ChatClientEventType_CHAT_CLIENT_EVENT_UNSUPPORTED:
    fields["type"] = "unsupported"

	default:
		fields["type"] = "invalid_event"
	}

	return structpb.NewStruct(fields)
}

func (s *typedServerStream) Send(payload *structpb.Struct) error {
	frame, err := toChatServerFrame(payload)
	if err != nil {
		return err
	}
	return s.stream.Send(frame)
}

func toChatServerFrame(payload *structpb.Struct) (*chatv1.ChatServerFrame, error) {
	if payload == nil {
		return nil, fmt.Errorf("empty chat event")
	}

	fields := payload.AsMap()
	frame := new(chatv1.ChatServerFrame)

	switch fields["type"] {
	case "message":
		messageFields, ok := fields["message"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("chat message event has no message")
		}
		messageStruct, err := structpb.NewStruct(messageFields)
		if err != nil {
			return nil, err
		}
		message := new(chatv1.MessageResponse)
		if err := grpcapi.ResponseToProto(messageStruct, message); err != nil {
			return nil, err
		}
		frame.Type = chatv1.ChatServerEventType_CHAT_SERVER_EVENT_MESSAGE
		frame.Message = message

	case "message_deleted":
		frame.Type = chatv1.ChatServerEventType_CHAT_SERVER_EVENT_MESSAGE_DELETED
		frame.ChatId = int32(numberValue(fields["chat_id"]))
		frame.MessageId = int32(numberValue(fields["message_id"]))

	case "error":
		frame.Type = chatv1.ChatServerEventType_CHAT_SERVER_EVENT_ERROR
		frame.Error, _ = fields["error"].(string)

	default:
		return nil, fmt.Errorf("unsupported chat event type %q", fields["type"])
	}

	return frame, nil
}

func numberValue(value any) int {
	switch number := value.(type) {
	case float64:
		return int(number)
	case int:
		return number
	case int32:
		return int(number)
	case json.Number:
		parsed, _ := number.Int64()
		return int(parsed)
	default:
		return 0
	}
}
