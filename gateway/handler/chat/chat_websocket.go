package chat

import (
	"context"
	"net/http"
	"time"

	"2026_2_PinPals/gateway/handler"
	chatws "2026_2_PinPals/gateway/websocket"
	chatv1 "2026_2_PinPals/gen/chat/v1"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) handleChatWebSocket(w http.ResponseWriter, r *http.Request, chatID int) {
	checkRequest := &chatv1.HasAccessRequest{ChatId: int32(chatID)}
	access, ok := handler.CallRPC(h.rpc, w, r, checkRequest, func(ctx context.Context, value *chatv1.HasAccessRequest) (*chatv1.HasAccessResponse, error) {
		return h.client.HasAccess(ctx, value)
	})
	if !ok {
		return
	}
	if !access.GetAllowed() {
		handler.WriteError(w, http.StatusNotFound, "чат не найден")
		return
	}
	streamCtx, cancel := handler.StreamContext(r)
	stream, err := h.client.Connect(streamCtx)
	if err != nil {
		cancel()
		h.rpc.WriteGRPCError(w, r, err)
		return
	}
	handshake := &chatv1.ChatClientFrame{Frame: &chatv1.ChatClientFrame_Handshake{Handshake: &chatv1.ChatHandshake{ChatId: int32(chatID)}}}
	if err := stream.Send(handshake); err != nil {
		cancel()
		h.rpc.WriteGRPCError(w, r, err)
		return
	}
	upgrader := websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024, CheckOrigin: chatws.OriginCheck(h.allowedOrigins)}
	connection, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		cancel()
		return
	}
	_ = connection.UnderlyingConn().SetDeadline(time.Time{})
	defer cancel()
	defer connection.Close()
	chatws.Bridge(streamCtx, connection, stream)
}

func (h *Handler) Watch(w http.ResponseWriter, r *http.Request) {
	chatws.Watch(w, r, h.rpc, chatws.OriginCheck(h.allowedOrigins), func(ctx context.Context) (chatv1.ChatService_WatchClient, error) {
		return h.client.Watch(ctx, &emptypb.Empty{})
	}, chatws.EventToHTTP)
}
