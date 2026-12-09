package gateway

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"

	chatv1 "2026_2_PinPals/gen/chat/v1"

	"google.golang.org/protobuf/types/known/emptypb"
)

type createChatHTTPRequest struct {
	UserID int `json:"user_id"`
}

type sendMessageHTTPRequest struct {
	Body      string `json:"body"`
	RelatedTo *int   `json:"related_to,omitempty"`
}

func (h *Handler) handleChats(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 3 {
		switch r.Method {
		case http.MethodGet:
			request := &chatv1.ListChatsRequest{}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *chatv1.ListChatsRequest) (*chatv1.ListChatsResponse, error) {
				return h.chat.ListChats(ctx, value)
			})
			if ok {
				items := make([]chatHTTP, 0, len(response.GetItems()))
				for _, item := range response.GetItems() {
					items = append(items, chatToHTTP(item))
				}
				writeJSON(w, http.StatusOK, items)
			}
		case http.MethodPost:
			body, ok := readJSON[createChatHTTPRequest](w, r)
			if !ok {
				return
			}
			if body.UserID < 1 || int64(body.UserID) > math.MaxInt32 {
				writeError(w, http.StatusBadRequest, "некорректный пользователь")
				return
			}
			request := &chatv1.CreateChatRequest{UserId: int32(body.UserID)}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *chatv1.CreateChatRequest) (*chatv1.ChatResponse, error) {
				return h.chat.CreateChat(ctx, value)
			})
			if ok {
				writeJSON(w, http.StatusCreated, chatToHTTP(response))
			}
		default:
			methodNotAllowed(w)
		}
		return
	}
	if len(parts) < 5 {
		writeError(w, http.StatusNotFound, "маршрут не найден")
		return
	}
	chatID, valid := parseID(parts[3])
	if !valid {
		writeError(w, http.StatusBadRequest, "некорректный ID чата")
		return
	}
	if len(parts) == 5 && parts[4] == "ws" {
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		h.handleChatWebSocket(w, r, chatID)
		return
	}
	if len(parts) == 5 && parts[4] == "messages" {
		switch r.Method {
		case http.MethodGet:
			limit, beforeID, ok := parseMessagesQuery(r)
			if !ok {
				writeError(w, http.StatusBadRequest, "некорректные параметры пагинации")
				return
			}
			request := &chatv1.ListMessagesRequest{ChatId: int32(chatID), Limit: int32(limit), BeforeId: int32(beforeID)}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *chatv1.ListMessagesRequest) (*chatv1.ListMessagesResponse, error) {
				return h.chat.ListMessages(ctx, value)
			})
			if ok {
				items := make([]messageHTTP, 0, len(response.GetItems()))
				for _, item := range response.GetItems() {
					items = append(items, messageToHTTP(item))
				}
				writeJSON(w, http.StatusOK, items)
			}
		case http.MethodPost:
			body, ok := readJSON[sendMessageHTTPRequest](w, r)
			if !ok {
				return
			}
			request := &chatv1.SendMessageRequest{ChatId: int32(chatID), Body: body.Body}
			if body.RelatedTo != nil {
				if *body.RelatedTo < 1 || int64(*body.RelatedTo) > math.MaxInt32 {
					writeError(w, http.StatusBadRequest, "некорректный идентификатор сообщения")
					return
				}
				relatedTo := int32(*body.RelatedTo)
				request.RelatedTo = &relatedTo
			}
			response, ok := callRPC(h, w, r, request, func(ctx context.Context, value *chatv1.SendMessageRequest) (*chatv1.MessageResponse, error) {
				return h.chat.SendMessage(ctx, value)
			})
			if ok {
				writeJSON(w, http.StatusCreated, messageToHTTP(response))
			}
		default:
			methodNotAllowed(w)
		}
		return
	}
	if len(parts) == 6 && parts[4] == "messages" {
		messageID, valid := parseID(parts[5])
		if !valid {
			writeError(w, http.StatusBadRequest, "некорректный ID сообщения")
			return
		}
		if r.Method != http.MethodDelete {
			methodNotAllowed(w)
			return
		}
		request := &chatv1.DeleteMessageRequest{ChatId: int32(chatID), MessageId: int32(messageID)}
		_, ok := callRPC(h, w, r, request, func(ctx context.Context, value *chatv1.DeleteMessageRequest) (*emptypb.Empty, error) {
			return h.chat.DeleteMessage(ctx, value)
		})
		if ok {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	writeError(w, http.StatusNotFound, "маршрут не найден")
}

func parseMessagesQuery(r *http.Request) (int, int, bool) {
	query := r.URL.Query()
	limit := 50
	beforeID := 0
	if values, exists := query["limit"]; exists {
		if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
			return 0, 0, false
		}
		parsed, err := strconv.Atoi(values[0])
		if err != nil {
			return 0, 0, false
		}
		limit = parsed
	}
	if values, exists := query["before_id"]; exists {
		if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
			return 0, 0, false
		}
		parsed, err := strconv.Atoi(values[0])
		if err != nil {
			return 0, 0, false
		}
		beforeID = parsed
	}
	return limit, beforeID, limit >= 1 && limit <= 100 && beforeID >= 0 && int64(beforeID) <= math.MaxInt32
}
