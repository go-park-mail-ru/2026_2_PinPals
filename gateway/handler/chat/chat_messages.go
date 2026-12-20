package chat

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	chatv1 "2026_2_PinPals/gen/chat/v1"

	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) handleMessages(w http.ResponseWriter, r *http.Request, chatID int) {
	switch r.Method {
	case http.MethodGet:
		limit, beforeID, ok := parseMessagesQuery(r)
		if !ok {
			handler.WriteError(w, http.StatusBadRequest, "некорректные параметры пагинации")
			return
		}
		request := &chatv1.ListMessagesRequest{ChatId: int32(chatID), Limit: int32(limit), BeforeId: int32(beforeID)}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *chatv1.ListMessagesRequest) (*chatv1.ListMessagesResponse, error) {
			return h.client.ListMessages(ctx, value)
		})
		if ok {
			items := make([]dto.MessageHTTP, 0, len(response.GetItems()))
			for _, item := range response.GetItems() {
				items = append(items, dto.MessageToHTTP(item))
			}
			handler.WriteJSON(w, http.StatusOK, items)
		}
	case http.MethodPost:
		body, ok := handler.ReadJSON[dto.SendMessageHTTPRequest](w, r)
		if !ok {
			return
		}
		request := &chatv1.SendMessageRequest{ChatId: int32(chatID), Body: body.Body}
		if body.RelatedTo != nil {
			if *body.RelatedTo < 1 || int64(*body.RelatedTo) > math.MaxInt32 {
				handler.WriteError(w, http.StatusBadRequest, "некорректный идентификатор сообщения")
				return
			}
			relatedTo := int32(*body.RelatedTo)
			request.RelatedTo = &relatedTo
		}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *chatv1.SendMessageRequest) (*chatv1.MessageResponse, error) {
			return h.client.SendMessage(ctx, value)
		})
		if ok {
			handler.WriteJSON(w, http.StatusCreated, dto.MessageToHTTP(response))
		}
	default:
		handler.MethodNotAllowed(w)
	}
}

func (h *Handler) deleteMessage(w http.ResponseWriter, r *http.Request, chatID int, rawMessageID string) {
	messageID, valid := handler.ParseID(rawMessageID)
	if !valid {
		handler.WriteError(w, http.StatusBadRequest, "некорректный ID сообщения")
		return
	}
	if r.Method != http.MethodDelete {
		handler.MethodNotAllowed(w)
		return
	}
	request := &chatv1.DeleteMessageRequest{ChatId: int32(chatID), MessageId: int32(messageID)}
	_, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *chatv1.DeleteMessageRequest) (*emptypb.Empty, error) {
		return h.client.DeleteMessage(ctx, value)
	})
	if ok {
		w.WriteHeader(http.StatusNoContent)
	}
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

func (h *Handler) markRead(w http.ResponseWriter, r *http.Request, chatID int) {
	if r.Method != http.MethodPatch {
		handler.MethodNotAllowed(w)
		return
	}
	var input dto.ReadChatRequest
	if r.ContentLength != 0 {
		var ok bool
		input, ok = handler.ReadJSON[dto.ReadChatRequest](w, r)
		if !ok {
			return
		}
	}
	q := &chatv1.MarkReadRequest{ChatId: int32(chatID), LastReadMessageId: input.LastReadMessageID}
	if _, ok := handler.CallRPC(h.rpc, w, r, q, func(ctx context.Context, q *chatv1.MarkReadRequest) (*emptypb.Empty, error) {
		return h.client.MarkRead(ctx, q)
	}); ok {
		w.WriteHeader(http.StatusNoContent)
	}
}
