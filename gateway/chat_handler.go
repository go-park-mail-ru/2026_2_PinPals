package gateway

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"
)

func (h *Handler) handleChats(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 3 {
		h.handleChatCollection(w, r)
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

	switch {
	case len(parts) == 5 && parts[4] == "ws":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		h.handleChatWebSocket(w, r, chatID)

	case len(parts) == 5 && parts[4] == "messages":
		h.handleChatMessages(w, r, chatID)

	case len(parts) == 6 && parts[4] == "messages":
		h.deleteChatMessage(w, r, chatID, parts[5])

	default:
		writeError(w, http.StatusNotFound, "маршрут не найден")
	}
}

func (h *Handler) handleChatCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.chat.ListChats(ctx, emptyPayload())
		})
		if ok {
			writeRPCItems(w, http.StatusOK, response)
		}

	case http.MethodPost:
		body, ok := readJSONMap(w, r)
		if !ok {
			return
		}
		payload, _ := newPayload(body)

		response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.chat.CreateChat(ctx, payload)
		})
		if ok {
			writeRPCJSON(w, http.StatusCreated, response)
		}

	default:
		methodNotAllowed(w)
	}
}

func (h *Handler) handleChatMessages(w http.ResponseWriter, r *http.Request, chatID int) {
	switch r.Method {
	case http.MethodGet:
		query, valid := parseMessagesQuery(r)
		if !valid {
			writeError(w, http.StatusBadRequest, "некорректные параметры пагинации")
			return
		}
		query["chat_id"] = chatID
		payload, _ := newPayload(query)

		response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.chat.ListMessages(ctx, payload)
		})
		if ok {
			writeRPCItems(w, http.StatusOK, response)
		}

	case http.MethodPost:
		body, ok := readJSONMap(w, r)
		if !ok {
			return
		}
		body["chat_id"] = chatID
		payload, _ := newPayload(body)

		response, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
			return h.chat.SendMessage(ctx, payload)
		})
		if ok {
			writeRPCJSON(w, http.StatusCreated, response)
		}

	default:
		methodNotAllowed(w)
	}
}

func (h *Handler) deleteChatMessage(
	w http.ResponseWriter,
	r *http.Request,
	chatID int,
	rawMessageID string,
) {
	messageID, valid := parseID(rawMessageID)
	if !valid {
		writeError(w, http.StatusBadRequest, "некорректный ID сообщения")
		return
	}
	if r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}

	payload, _ := newPayload(map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
	})
	_, ok := h.call(w, r, func(ctx context.Context) (*structpb.Struct, error) {
		return h.chat.DeleteMessage(ctx, payload)
	})
	if ok {
		w.WriteHeader(http.StatusNoContent)
	}
}

func parseMessagesQuery(r *http.Request) (map[string]any, bool) {
	query := r.URL.Query()
	limit := 50
	beforeID := 0

	if values, exists := query["limit"]; exists {
		if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
			return nil, false
		}
		parsed, err := strconv.Atoi(values[0])
		if err != nil {
			return nil, false
		}
		limit = parsed
	}

	if values, exists := query["before_id"]; exists {
		if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
			return nil, false
		}
		parsed, err := strconv.Atoi(values[0])
		if err != nil {
			return nil, false
		}
		beforeID = parsed
	}

	if limit < 1 || limit > 100 || beforeID < 0 {
		return nil, false
	}

	return map[string]any{
		"limit":     limit,
		"before_id": beforeID,
	}, true
}
