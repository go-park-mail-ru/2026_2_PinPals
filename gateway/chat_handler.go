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
			query, ok := parseMessagesQuery(r)
			if !ok {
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
		return
	}

	writeError(w, http.StatusNotFound, "маршрут не найден")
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
