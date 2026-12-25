package chat

import (
	"context"
	"math"
	"net/http"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	chatv1 "2026_2_PinPals/gen/chat/v1"
)

type Handler struct {
	client         chatv1.ChatServiceClient
	rpc            handler.RPC
	allowedOrigins []string
}

func NewHandler(client chatv1.ChatServiceClient, rpc handler.RPC, allowedOrigins []string) *Handler {
	return &Handler{
		client:         client,
		rpc:            rpc,
		allowedOrigins: allowedOrigins,
	}
}

func (h *Handler) ServeChats(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 3 {
		h.handleChatCollection(w, r)
		return
	}
	if len(parts) < 5 {
		handler.WriteError(w, http.StatusNotFound, "маршрут не найден")
		return
	}
	chatID, valid := handler.ParseID(parts[3])
	if !valid {
		handler.WriteError(w, http.StatusBadRequest, "некорректный ID чата")
		return
	}
	if len(parts) == 5 && parts[4] == "read" {
		h.markRead(w, r, chatID)
		return
	}
	if len(parts) == 5 && parts[4] == "ws" {
		if r.Method != http.MethodGet {
			handler.MethodNotAllowed(w)
			return
		}
		h.handleChatWebSocket(w, r, chatID)
		return
	}
	if len(parts) == 5 && parts[4] == "messages" {
		h.handleMessages(w, r, chatID)
		return
	}
	if len(parts) == 6 && parts[4] == "messages" {
		h.deleteMessage(w, r, chatID, parts[5])
		return
	}
	handler.WriteError(w, http.StatusNotFound, "маршрут не найден")
}

func (h *Handler) handleChatCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		request := &chatv1.ListChatsRequest{}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *chatv1.ListChatsRequest) (*chatv1.ListChatsResponse, error) {
			return h.client.ListChats(ctx, value)
		})
		if ok {
			items := make([]dto.ChatHTTP, 0, len(response.GetItems()))
			for _, item := range response.GetItems() {
				items = append(items, dto.ChatToHTTP(item))
			}
			handler.WriteJSON(w, http.StatusOK, items)
		}
	case http.MethodPost:
		body, ok := handler.ReadJSON[dto.CreateChatHTTPRequest](w, r)
		if !ok {
			return
		}
		if body.UserID < 1 || int64(body.UserID) > math.MaxInt32 {
			handler.WriteError(w, http.StatusBadRequest, "некорректный пользователь")
			return
		}
		request := &chatv1.CreateChatRequest{UserId: int32(body.UserID)}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *chatv1.CreateChatRequest) (*chatv1.ChatResponse, error) {
			return h.client.CreateChat(ctx, value)
		})
		if ok {
			handler.WriteJSON(w, http.StatusCreated, dto.ChatToHTTP(response))
		}
	default:
		handler.MethodNotAllowed(w)
	}
}
